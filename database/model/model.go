package model

import (
	"fmt"

	"github.com/sharif102007/4x-ui/v2/util/json_util"
	"github.com/sharif102007/4x-ui/v2/xray"
)

type Protocol string

const (
	VMESS       Protocol = "vmess"
	VLESS       Protocol = "vless"
	DOKODEMO    Protocol = "dokodemo-door"
	HTTP        Protocol = "http"
	Trojan      Protocol = "trojan"
	Shadowsocks Protocol = "shadowsocks"
	Socks       Protocol = "socks"
	WireGuard   Protocol = "wireguard"
)

type User struct {
	Id          int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	LoginSecret string `json:"loginSecret"`
}

type Inbound struct {
	Id                   int                  `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	UserId               int                  `json:"-"`
	Up                   int64                `json:"up" form:"up"`
	Down                 int64                `json:"down" form:"down"`
	Total                int64                `json:"total" form:"total"`
	AllTime              int64                `json:"allTime" form:"allTime" gorm:"default:0"`
	TrafficReset         string               `json:"trafficReset" form:"trafficReset" gorm:"default:never"`
	QuotaBlocked         bool                 `json:"-" gorm:"default:false"`
	LastTrafficResetTime int64                `json:"lastTrafficResetTime" form:"lastTrafficResetTime" gorm:"default:0"`
	Remark               string               `json:"remark" form:"remark"`
	Enable               bool                 `json:"enable" form:"enable"`
	ExpiryTime           int64                `json:"expiryTime" form:"expiryTime"`
	ClientStats          []xray.ClientTraffic `gorm:"foreignKey:InboundId;references:Id" json:"clientStats" form:"clientStats"`

	// config part
	Listen             string   `json:"listen" form:"listen"`
	Port               int      `json:"port" form:"port"`
	Protocol           Protocol `json:"protocol" form:"protocol"`
	Settings           string   `json:"settings" form:"settings"`
	StreamSettings     string   `json:"streamSettings" form:"streamSettings"`
	Tag                string   `json:"tag" form:"tag" gorm:"unique"`
	Sniffing           string   `json:"sniffing" form:"sniffing"`
	Allocate           string   `json:"allocate" form:"allocate"`
	PayloadBypass      bool     `json:"payloadBypass" form:"payloadBypass" gorm:"default:false"`
	PayloadBackendPort int      `json:"payloadBackendPort" gorm:"default:0"`
}

type OutboundTraffics struct {
	Id    int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	Tag   string `json:"tag" form:"tag" gorm:"unique"`
	Up    int64  `json:"up" form:"up" gorm:"default:0"`
	Down  int64  `json:"down" form:"down" gorm:"default:0"`
	Total int64  `json:"total" form:"total" gorm:"default:0"`
}

type InboundClientIps struct {
	Id          int    `json:"id" gorm:"primaryKey;autoIncrement"`
	ClientEmail string `json:"clientEmail" form:"clientEmail" gorm:"unique"`
	Ips         string `json:"ips" form:"ips"`
}

func (i *Inbound) GenXrayInboundConfig() *xray.InboundConfig {
	listen := i.Listen
	port := i.Port
	if i.PayloadBypass && i.PayloadBackendPort > 0 {
		listen = "127.0.0.1"
		port = i.PayloadBackendPort
	}
	if listen != "" {
		listen = fmt.Sprintf("\"%v\"", listen)
	}
	return &xray.InboundConfig{
		Listen:         json_util.RawMessage(listen),
		Port:           port,
		Protocol:       string(i.Protocol),
		Settings:       json_util.RawMessage(i.Settings),
		StreamSettings: json_util.RawMessage(i.StreamSettings),
		Tag:            i.Tag,
		Sniffing:       json_util.RawMessage(i.Sniffing),
		Allocate:       json_util.RawMessage(i.Allocate),
	}
}

type Setting struct {
	Id    int    `json:"id" form:"id" gorm:"primaryKey;autoIncrement"`
	Key   string `json:"key" form:"key"`
	Value string `json:"value" form:"value"`
}

type Client struct {
	ID           string `json:"id"`
	Security     string `json:"security"`
	Password     string `json:"password"`
	Flow         string `json:"flow"`
	Email        string `json:"email"`
	LimitIP      int    `json:"limitIp"`
	TotalGB      int64  `json:"totalGB" form:"totalGB"`
	ExpiryTime   int64  `json:"expiryTime" form:"expiryTime"`
	Enable       bool   `json:"enable" form:"enable"`
	TgID         int64  `json:"tgId" form:"tgId"`
	SubID        string `json:"subId" form:"subId"`
	Comment      string `json:"comment" form:"comment"`
	Reset        int    `json:"reset" form:"reset"`
	SpeedLimit   bool   `json:"speedLimit" form:"speedLimit"`
	DownloadMbps int    `json:"downloadMbps" form:"downloadMbps"`
	UploadMbps   int    `json:"uploadMbps" form:"uploadMbps"`
}
