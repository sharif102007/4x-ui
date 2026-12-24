package service

import (
	"encoding/json"
	"errors"
	"sync"
	stdatomic "sync/atomic"

	"github.com/sharif102007/4x-ui/v2/logger"
	"github.com/sharif102007/4x-ui/v2/xray"

	"go.uber.org/atomic"
)

var (
	activeProcess     stdatomic.Pointer[xray.Process]
	manuallyStopped   atomic.Bool
	dirtyRuntime      atomic.Bool
	lock              sync.Mutex
	isNeedXrayRestart atomic.Bool
)

type XrayService struct {
	inboundService InboundService
	settingService SettingService
}

func currentProcess() *xray.Process        { return activeProcess.Load() }
func (s *XrayService) IsXrayRunning() bool { return currentProcess().IsRunning() }
func (s *XrayService) IsStopped() bool     { return manuallyStopped.Load() }
func (s *XrayService) GetXrayErr() error {
	if p := currentProcess(); p != nil {
		return p.GetErr()
	}
	return nil
}
func (s *XrayService) GetXrayResult() string {
	if p := currentProcess(); p != nil && !p.IsRunning() {
		return p.GetResult()
	}
	return ""
}
func (s *XrayService) GetXrayVersion() string {
	if p := currentProcess(); p != nil {
		return p.GetVersion()
	}
	return "Unknown"
}

func RemoveIndex(s []interface{}, index int) []interface{} {
	return append(s[:index], s[index+1:]...)
}

func (s *XrayService) GetXrayConfig() (*xray.Config, error) { return s.buildConfig(false) }
func (s *XrayService) buildConfig(apply bool) (*xray.Config, error) {
	templateConfig, err := s.settingService.GetXrayConfigTemplate()
	if err != nil {
		return nil, err
	}

	xrayConfig := &xray.Config{}
	err = json.Unmarshal([]byte(templateConfig), xrayConfig)
	if err != nil {
		return nil, err
	}

	if apply {
		if err, _ := s.inboundService.AddTraffic(nil, nil); err != nil {
			return nil, err
		}
	}

	inbounds, err := s.inboundService.GetAllInbounds()
	if err != nil {
		return nil, err
	}
	bandwidthLimits := make([]xrayBandwidthLimit, 0)
	for _, inbound := range inbounds {
		if !inbound.Enable {
			continue
		}
		// get settings clients
		settings := map[string]interface{}{}
		_ = json.Unmarshal([]byte(inbound.Settings), &settings)
		clients, ok := settings["clients"].([]interface{})
		if ok {
			clientStats := inbound.ClientStats
			enableMap := make(map[string]bool, len(clientStats))
			for _, clientTraffic := range clientStats {
				enableMap[clientTraffic.Email] = clientTraffic.Enable
			}

			var finalClients []interface{}
			for _, raw := range clients {
				c, ok := raw.(map[string]interface{})
				if !ok {
					continue
				}
				email, _ := c["email"].(string)
				if enable, exists := enableMap[email]; exists && !enable {
					logger.Infof("Remove Inbound User %s due to expiration or traffic limit", email)
					continue
				}
				if manualEnable, ok := c["enable"].(bool); ok && !manualEnable {
					continue
				}

				if limit, ok := collectXrayBandwidthLimit(c); ok {
					bandwidthLimits = append(bandwidthLimits, limit)
				}

				for key := range c {
					if key != "email" && key != "id" && key != "password" && key != "flow" && key != "method" {
						delete(c, key)
					}
				}
				if flow, ok := c["flow"].(string); ok && flow == "xtls-rprx-vision-udp443" {
					c["flow"] = "xtls-rprx-vision"
				}
				finalClients = append(finalClients, c)
			}

			settings["clients"] = finalClients
			modifiedSettings, err := json.MarshalIndent(settings, "", "  ")
			if err != nil {
				return nil, err
			}
			inbound.Settings = string(modifiedSettings)
		}

		if len(inbound.StreamSettings) > 0 {
			// Unmarshal stream JSON
			var stream map[string]interface{}
			json.Unmarshal([]byte(inbound.StreamSettings), &stream)

			// Remove the "settings" field under "tlsSettings" and "realitySettings"
			tlsSettings, ok1 := stream["tlsSettings"].(map[string]interface{})
			realitySettings, ok2 := stream["realitySettings"].(map[string]interface{})
			if ok1 || ok2 {
				if ok1 {
					delete(tlsSettings, "settings")
				} else if ok2 {
					delete(realitySettings, "settings")
				}
			}

			delete(stream, "externalProxy")

			newStream, err := json.MarshalIndent(stream, "", "  ")
			if err != nil {
				return nil, err
			}
			inbound.StreamSettings = string(newStream)
		}

		inboundConfig := inbound.GenXrayInboundConfig()
		xrayConfig.InboundConfigs = append(xrayConfig.InboundConfigs, *inboundConfig)
	}
	if !apply {
		return xrayConfig, injectXrayBandwidthConfig(xrayConfig, bandwidthLimits)
	}
	if err := addXrayBandwidthConfig(xrayConfig, bandwidthLimits); err != nil {
		recordXrayLimitStatus(0, err)
		logger.Errorf("xray: per-client speed limits are NOT enforced: %v", err)
	} else {
		recordXrayLimitStatus(len(bandwidthLimits), nil)
	}
	return xrayConfig, nil
}

func (s *XrayService) GetXrayTraffic() ([]*xray.Traffic, []*xray.ClientTraffic, error) {
	if !s.IsXrayRunning() {
		err := errors.New("xray is not running")
		logger.Debug("Attempted to fetch Xray traffic, but Xray is not running:", err)
		return nil, nil, err
	}
	var api xray.XrayAPI
	if err := api.Init(currentProcess().GetAPIPort()); err != nil {
		return nil, nil, err
	}
	defer api.Close()

	traffic, clientTraffic, err := api.GetTraffic(true)
	if err != nil {
		logger.Debug("Failed to fetch Xray traffic:", err)
		return nil, nil, err
	}
	return traffic, clientTraffic, nil
}

func (s *XrayService) RestartXray(isForce bool) error {
	lock.Lock()
	defer lock.Unlock()
	if !isForce && manuallyStopped.Load() {
		return nil
	}
	logger.Debug("restart xray, force:", isForce)

	// Restore public payload-gateway listeners before building the hidden Xray backends.
	if err := s.inboundService.ReconcilePayloadBypasses(); err != nil {
		return err
	}

	dirty := dirtyRuntime.Swap(false)
	xrayConfig, err := s.buildConfig(true)
	if err != nil {
		return err
	}

	p := currentProcess()
	if p.IsRunning() {
		if !isForce && !dirty && p.GetConfig().Equals(xrayConfig) {
			logger.Debug("It does not need to restart xray")
			return nil
		}
		if err := p.Stop(); err != nil {
			return err
		}
	}
	manuallyStopped.Store(false)
	p = xray.NewProcess(xrayConfig)
	err = p.Start()
	activeProcess.Store(p)
	if err != nil {
		return err
	}
	return nil
}

func (s *XrayService) StopXray() error {
	lock.Lock()
	defer lock.Unlock()
	logger.Debug("Attempting to stop Xray...")
	manuallyStopped.Store(true)
	if p := currentProcess(); p.IsRunning() {
		return p.Stop()
	}
	return nil
}

func (s *XrayService) SetToNeedRestart() {
	dirtyRuntime.Store(true)
	isNeedXrayRestart.Store(true)
}

func (s *XrayService) IsNeedRestartAndSetFalse() bool {
	return isNeedXrayRestart.CompareAndSwap(true, false)
}
