package job

import (
	"bufio"
	"encoding/json"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"time"

	"github.com/sharif102007/4x-ui/v2/database"
	"github.com/sharif102007/4x-ui/v2/database/model"
	"github.com/sharif102007/4x-ui/v2/logger"
	"github.com/sharif102007/4x-ui/v2/web/service"
	"github.com/sharif102007/4x-ui/v2/xray"
)

type CheckClientIpJob struct {
	lastClear int64
	nextCheck time.Time
	installed bool
	limits    map[string]int
}

func NewCheckClientIpJob() *CheckClientIpJob { return new(CheckClientIpJob) }
func (j *CheckClientIpJob) Run() {
	if j.lastClear == 0 {
		j.lastClear = time.Now().Unix()
	}

	rotate := time.Now().Unix()-j.lastClear >= 3600
	limits, err := service.ClientIPLimits()
	if err != nil {
		logger.Warning("client IP index: ", err)
		return
	}
	j.limits = limits
	active := len(limits) > 0
	if active && time.Now().After(j.nextCheck) {
		j.installed = j.checkFail2BanInstalled()
		j.nextCheck = time.Now().Add(time.Minute)
	}
	if !(active && j.installed) && !rotate {
		return
	}
	accessLogPath, err := xray.GetAccessLogPath()
	if err != nil || accessLogPath == "" || accessLogPath == "none" {
		if rotate {
			j.lastClear = time.Now().Unix()
		}
		return
	}
	if (active && j.installed && j.processLogFile(accessLogPath)) || rotate {
		j.clearAccessLog(accessLogPath)
	}
}

func (j *CheckClientIpJob) clearAccessLog(accessLogPath string) {
	logAccessP, err := os.OpenFile(xray.GetAccessPersistentLogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		j.checkError(err)
		return
	}
	defer logAccessP.Close()
	file, err := os.Open(accessLogPath)
	if err != nil {
		return
	}
	defer file.Close()
	if _, err = io.Copy(logAccessP, file); err != nil {
		j.checkError(err)
		return
	}
	if err = os.Truncate(accessLogPath, 0); err != nil {
		j.checkError(err)
		return
	}
	j.lastClear = time.Now().Unix()
}

var ipRegex = regexp.MustCompile(`from (?:tcp:|udp:)?\[?([0-9a-fA-F\.:]+)\]?:\d+ accepted`)
var emailRegex = regexp.MustCompile(`email: (.+)$`)

func (j *CheckClientIpJob) processLogFile(accessLogPath string) bool {
	file, err := os.Open(accessLogPath)
	if err != nil {
		return false
	}
	defer file.Close()

	inboundClientIps := make(map[string]map[string]struct{}, 100)

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()

		ipMatches := ipRegex.FindStringSubmatch(line)
		if len(ipMatches) < 2 {
			continue
		}

		ip := ipMatches[1]

		if ip == "127.0.0.1" || ip == "::1" {
			continue
		}

		emailMatches := emailRegex.FindStringSubmatch(line)
		if len(emailMatches) < 2 {
			continue
		}
		email := emailMatches[1]
		if j.limits[email] <= 0 {
			continue
		}

		if _, exists := inboundClientIps[email]; !exists {
			inboundClientIps[email] = make(map[string]struct{})
		}
		inboundClientIps[email][ip] = struct{}{}
	}

	if scanner.Err() != nil {
		return false
	}
	shouldCleanLog := false
	for email, uniqueIps := range inboundClientIps {

		ips := make([]string, 0, len(uniqueIps))
		for ip := range uniqueIps {
			ips = append(ips, ip)
		}
		sort.Strings(ips)

		record, err := j.getInboundClientIps(email)
		if database.IsNotFound(err) {
			record = &model.InboundClientIps{ClientEmail: email}
		} else if err != nil {
			continue
		}
		data, err := json.Marshal(ips)
		if err != nil {
			continue
		}
		if string(data) != record.Ips {
			record.Ips = string(data)
			if err = database.GetDB().Save(record).Error; err != nil {
				logger.Warning("save IPs: ", err)
				continue
			}
		}
		limit := j.limits[email]
		if limit <= 0 {
			continue
		}
		if len(ips) > limit {
			out, err := os.OpenFile(xray.GetIPLimitLogPath(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
			if err != nil {
				return false
			}
			logIP := log.New(out, "", log.LstdFlags)
			for _, ip := range ips[limit:] {
				logIP.Printf("[LIMIT_IP] Email = %s || SRC = %s", email, ip)
			}
			out.Close()
		}
		shouldCleanLog = true
	}

	return shouldCleanLog
}

func (j *CheckClientIpJob) checkFail2BanInstalled() bool {
	_, err := exec.LookPath("fail2ban-client")
	return err == nil
}

func (j *CheckClientIpJob) checkError(e error) {
	if e != nil {
		logger.Warning("client ip job err:", e)
	}
}

func (j *CheckClientIpJob) getInboundClientIps(clientEmail string) (*model.InboundClientIps, error) {
	db := database.GetDB()
	InboundClientIps := &model.InboundClientIps{}
	err := db.Model(model.InboundClientIps{}).Where("client_email = ?", clientEmail).First(InboundClientIps).Error
	if err != nil {
		return nil, err
	}
	return InboundClientIps, nil
}
