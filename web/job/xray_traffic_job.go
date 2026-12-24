package job

import (
	"github.com/sharif102007/4x-ui/v2/database"
	"github.com/sharif102007/4x-ui/v2/logger"
	"github.com/sharif102007/4x-ui/v2/web/service"
	"github.com/sharif102007/4x-ui/v2/xray"
)

type XrayTrafficJob struct {
	xrayService    service.XrayService
	inboundService service.InboundService
	generation     uint64
	pending        bool
	traffic        []*xray.Traffic
	clients        []*xray.ClientTraffic
}

func NewXrayTrafficJob() *XrayTrafficJob {
	return new(XrayTrafficJob)
}

func (j *XrayTrafficJob) Run() {
	gen := database.Generation.Load()
	if j.generation != gen {
		j.pending = false
		j.traffic = nil
		j.clients = nil
		j.generation = gen
	}
	if !j.pending {
		if !j.xrayService.IsXrayRunning() {
			return
		}
		var err error
		j.traffic, j.clients, err = j.xrayService.GetXrayTraffic()
		if err != nil {
			return
		}
		j.pending = true
	}
	err, restart := j.inboundService.AddTraffic(j.traffic, j.clients)
	if err != nil {
		logger.Warning("traffic batch retained for retry: ", err)
		return
	}
	j.pending = false
	j.traffic = nil
	j.clients = nil
	if restart {
		j.xrayService.SetToNeedRestart()
	}
}
