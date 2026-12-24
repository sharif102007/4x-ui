package xray

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sharif102007/4x-ui/v2/config"
	"github.com/sharif102007/4x-ui/v2/logger"
	"github.com/sharif102007/4x-ui/v2/util/common"
)

func GetBinaryName() string {
	return fmt.Sprintf("xray-%s-%s", runtime.GOOS, runtime.GOARCH)
}

func GetBinaryPath() string {
	return config.GetBinFolderPath() + "/" + GetBinaryName()
}

func GetConfigPath() string {
	return config.GetBinFolderPath() + "/config.json"
}

func GetGeositePath() string {
	return config.GetBinFolderPath() + "/geosite.dat"
}

func GetGeoipPath() string {
	return config.GetBinFolderPath() + "/geoip.dat"
}

func GetIPLimitLogPath() string {
	return config.GetLogFolder() + "/3xipl.log"
}

func GetIPLimitBannedLogPath() string {
	return config.GetLogFolder() + "/3xipl-banned.log"
}

func GetIPLimitBannedPrevLogPath() string {
	return config.GetLogFolder() + "/3xipl-banned.prev.log"
}

func GetAccessPersistentLogPath() string {
	return config.GetLogFolder() + "/3xipl-ap.log"
}

func GetAccessPersistentPrevLogPath() string {
	return config.GetLogFolder() + "/3xipl-ap.prev.log"
}

func GetAccessLogPath() (string, error) {
	config, err := os.ReadFile(GetConfigPath())
	if err != nil {
		logger.Warningf("Failed to read configuration file: %s", err)
		return "", err
	}

	var cfg struct{ Log struct{ Access string } }
	if err := json.Unmarshal(config, &cfg); err != nil {
		return "", err
	}
	return cfg.Log.Access, nil
}

type Process struct{ *process }

func NewProcess(xrayConfig *Config) *Process {
	return &Process{newProcess(xrayConfig)}
}

type process struct {
	cmd     *exec.Cmd
	running atomic.Bool
	done    chan struct{}
	mu      sync.RWMutex

	version string
	apiPort int

	onlineClients []string

	config    *Config
	logWriter *LogWriter
	exitErr   error
	startTime time.Time
}

func newProcess(config *Config) *process {
	return &process{
		version: "Unknown", done: make(chan struct{}),
		config:    config,
		logWriter: NewLogWriter(),
		startTime: time.Now(),
	}
}

func (p *Process) IsRunning() bool { return p != nil && p.running.Load() }
func (p *Process) PID() int {
	if !p.IsRunning() {
		return 0
	}
	return p.cmd.Process.Pid
}
func (p *process) GetErr() error { p.mu.RLock(); defer p.mu.RUnlock(); return p.exitErr }
func (p *process) GetResult() string {
	line := p.logWriter.last()
	if err := p.GetErr(); line == "" && err != nil {
		return err.Error()
	}
	return line
}

func (p *process) GetVersion() string {
	return p.version
}

func (p *Process) GetAPIPort() int {
	if p == nil {
		return 0
	}
	return p.apiPort
}

func (p *Process) GetConfig() *Config {
	return p.config
}

func (p *Process) GetOnlineClients() []string {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]string(nil), p.onlineClients...)
}

func (p *Process) SetOnlineClients(users []string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onlineClients = users
}

func (p *Process) GetUptime() uint64 {
	return uint64(time.Since(p.startTime).Seconds())
}

func (p *process) refreshAPIPort() {
	for _, inbound := range p.config.InboundConfigs {
		if inbound.Tag == "api" {
			p.apiPort = inbound.Port
			break
		}
	}
}

func (p *process) refreshVersion() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, GetBinaryPath(), "-version")
	data, err := cmd.Output()
	if err != nil {
		p.version = "Unknown"
	} else {
		datas := bytes.Split(data, []byte(" "))
		if len(datas) <= 1 {
			p.version = "Unknown"
		} else {
			p.version = string(datas[1])
		}
	}
}

func (p *process) Start() (err error) {
	if p.running.Load() {
		return errors.New("xray is already running")
	}

	defer func() {
		if err != nil {
			p.mu.Lock()
			p.exitErr = err
			p.mu.Unlock()
		}
	}()
	data, err := json.MarshalIndent(p.config, "", "  ")
	if err != nil {
		return common.NewErrorf("Failed to generate XRAY configuration files: %v", err)
	}

	err = os.MkdirAll(config.GetLogFolder(), 0o770)
	if err != nil {
		logger.Warningf("Failed to create log folder: %s", err)
	}

	configPath := GetConfigPath()
	err = os.WriteFile(configPath, data, 0600)
	if err != nil {
		return common.NewErrorf("Failed to write configuration file: %v", err)
	}

	cmd := exec.Command(GetBinaryPath(), "-c", configPath)
	p.cmd = cmd

	cmd.Stdout = p.logWriter
	cmd.Stderr = p.logWriter

	p.refreshVersion()
	p.refreshAPIPort()
	if err = cmd.Start(); err != nil {
		return err
	}
	p.running.Store(true)
	go func() {
		waitErr := cmd.Wait()
		p.mu.Lock()
		p.exitErr = waitErr
		p.mu.Unlock()
		p.running.Store(false)
		close(p.done)
	}()
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(100 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case <-p.done:
			return fmt.Errorf("xray exited during startup: %s", p.GetResult())
		case <-deadline.C:
			_ = p.Stop()
			return errors.New("xray API readiness timed out")
		case <-poll.C:
			if p.apiPort <= 0 {
				return nil
			}
			conn, dialErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p.apiPort), 200*time.Millisecond)
			if dialErr == nil {
				conn.Close()
				return nil
			}
		}
	}
}

func (p *process) Stop() error {
	if !p.running.Load() {
		return nil
	}
	if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	select {
	case <-p.done:
		return nil
	case <-time.After(4 * time.Second):
	}
	if err := p.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	select {
	case <-p.done:
		return nil
	case <-time.After(time.Second):
		return errors.New("xray stop timeout")
	}
}

func writeCrachReport(m []byte) error {
	crashReportPath := config.GetBinFolderPath() + "/core_crash_" + time.Now().Format("20060102_150405") + ".log"
	return os.WriteFile(crashReportPath, m, os.ModePerm)
}
