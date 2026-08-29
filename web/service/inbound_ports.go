package service

import (
	"fmt"

	"github.com/sharif102007/4x-ui/v2/database"
	"github.com/sharif102007/4x-ui/v2/database/model"
)

// externalPortOwner reports ports managed outside the Xray inbound table.
// It keeps Xray, SSH Manager, panel and subscription listeners from being
// configured on top of each other.
func (s *InboundService) externalPortOwner(port int) string {
	if port <= 0 {
		return ""
	}
	db := database.GetDB()
	if db == nil {
		return ""
	}
	if db.Migrator().HasTable(&model.SshInbound{}) {
		var inbounds []model.SshInbound
		if err := db.Find(&inbounds).Error; err == nil {
			for _, in := range inbounds {
				switch port {
				case in.ListenPort:
					return fmt.Sprintf("SSH inbound %q (listen port)", in.Name)
				case in.BackendSshPort:
					return fmt.Sprintf("SSH inbound %q (backend port)", in.Name)
				case in.GatewayPort:
					return fmt.Sprintf("SSH inbound %q (payload gateway port)", in.Name)
				case in.UdpRelayPort:
					return fmt.Sprintf("SSH inbound %q (UDP relay port)", in.Name)
				}
			}
		}
	}
	settings := SettingService{}
	if p, err := settings.GetPort(); err == nil && p == port {
		return "the 4x-ui panel"
	}
	if enabled, _ := settings.GetSubEnable(); enabled {
		if p, err := settings.GetSubPort(); err == nil && p == port {
			return "the subscription server"
		}
	}
	return ""
}

func (s *InboundService) checkExternalPortConflict(port int) error {
	if owner := s.externalPortOwner(port); owner != "" {
		return fmt.Errorf("port %d is already used by %s", port, owner)
	}
	return nil
}
