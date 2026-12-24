package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sharif102007/4x-ui/v2/database"
	"github.com/sharif102007/4x-ui/v2/database/model"
	"github.com/sharif102007/4x-ui/v2/logger"

	"gorm.io/gorm"
)

const sshNftTable = "fourxui_ssh"

var (
	sshLimitStop   chan struct{}
	sshLimitWG     sync.WaitGroup
	sshPollMu      sync.Mutex
	sshLifecycleMu sync.Mutex
	uidCache       map[string]int
	uidFileTime    time.Time
	uidExpiry      time.Time
	sshLastBytes   = map[int]int64{}

	sshPolicySignature string
	// One table dump contains every named counter. The old implementation ran
	// two `nft` processes per user every five seconds, which caused periodic CPU
	// and I/O spikes on small VPS instances.
	nftCounterPattern = regexp.MustCompile(`(?s)\bcounter\s+user_([0-9]+)_(?:up|down)\s*\{[^}]*?\bbytes\s+([0-9]+)\b`)
)

func validResetFlow(v string) bool {
	switch v {
	case "", "never", "daily", "weekly", "monthly":
		return true
	}
	return false
}

func validateUserLimits(u *model.SshUser) error {
	if u.TrafficLimit < 0 {
		return errors.New("traffic limit cannot be negative")
	}
	if !validResetFlow(u.ResetFlow) {
		return errors.New("invalid reset flow")
	}
	if u.DownloadMbps < 0 || u.UploadMbps < 0 {
		return errors.New("speed cannot be negative")
	}
	if u.DownloadMbps > 100000 || u.UploadMbps > 100000 {
		return errors.New("speed limit is too large")
	}
	if u.ResetFlow == "" {
		u.ResetFlow = "never"
	}
	if !u.SpeedLimit {
		u.DownloadMbps, u.UploadMbps = 0, 0
	}
	return nil
}

func (s *SshManagerService) ResetUserTraffic(id int) error {
	sshPollMu.Lock()
	defer sshPollMu.Unlock()
	var u model.SshUser
	if err := database.GetDB().First(&u, id).Error; err != nil {
		return err
	}
	totals, err := readAllSSHBytes()
	if err != nil && sshPolicySignature != "" {
		return fmt.Errorf("read counters before reset: %w", err)
	}
	return s.resetUsage(&u, totals, time.Now())
}
func (s *SshManagerService) resetUsage(u *model.SshUser, totals map[int]int64, now time.Time) error {
	if err := database.GetDB().Model(&model.SshUser{}).Where("id = ?", u.Id).Updates(map[string]any{"traffic_used": 0, "last_reset_time": now.UnixMilli()}).Error; err != nil {
		return err
	}
	if total, ok := totals[u.Id]; ok {
		sshLastBytes[u.Id] = total
	} else {
		delete(sshLastBytes, u.Id)
	}
	u.TrafficUsed = 0
	u.LastResetTime = now.UnixMilli()
	if u.QuotaBlocked && !u.Enable && (u.ExpiryTime <= 0 || now.UnixMilli() < u.ExpiryTime) {
		if err := s.setUserState(u.Id, true, false); err != nil {
			return err
		}
		u.Enable = true
		u.QuotaBlocked = false
	}
	return nil
}

func shouldReset(u *model.SshUser, now time.Time) bool {
	if u.ResetFlow == "" || u.ResetFlow == "never" {
		return false
	}
	if u.LastResetTime == 0 {
		return true
	}
	last := time.UnixMilli(u.LastResetTime)
	switch u.ResetFlow {
	case "daily":
		return now.YearDay() != last.YearDay() || now.Year() != last.Year()
	case "weekly":
		y, w := now.ISOWeek()
		ly, lw := last.ISOWeek()
		return y != ly || w != lw
	case "monthly":
		return now.Year() != last.Year() || now.Month() != last.Month()
	}
	return false
}

func userUID(name string) (int, error) {
	if uid, ok := uidCache[name]; ok {
		return uid, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "id", "-u", name).Output()
	if err != nil {
		return 0, fmt.Errorf("lookup uid for %s: %w", name, err)
	}
	uid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err == nil && uidCache != nil {
		uidCache[name] = uid
	}
	return uid, err
}

// One passwd scan on first use, account changes or expiry. NSS-only accounts use id.
func refreshUIDs() {
	info, err := os.Stat("/etc/passwd")
	if err == nil && uidCache != nil && uidFileTime.Equal(info.ModTime()) && time.Now().Before(uidExpiry) {
		return
	}
	uidCache = map[string]int{}
	uidExpiry = time.Now().Add(5 * time.Minute)
	if err != nil {
		return
	}
	uidFileTime = info.ModTime()
	data, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.SplitN(line, ":", 4)
		if len(parts) < 4 {
			continue
		}
		if uid, err := strconv.Atoi(parts[2]); err == nil {
			uidCache[parts[0]] = uid
		}
	}
}

func sshMark(id int) int { return 0x100000 + id }
func sshCounterName(id int, direction string) string {
	return fmt.Sprintf("user_%d_%s", id, direction)
}

func rateBytesPerSecond(mbps int) int64 {
	if mbps <= 0 {
		return 0
	}
	return int64(mbps) * 1000 * 1000 / 8
}

func nftRateRule(mark, mbps int, counter string) string {
	if mbps <= 0 {
		return ""
	}
	rate := rateBytesPerSecond(mbps)
	// Keep the fallback policer from dropping normal short UDP/game bursts too
	// aggressively. HTB is the primary shaper; this one-second bounded burst
	// remains a safety net when queue shaping is unavailable.
	burst := rate
	if burst < 256*1024 {
		burst = 256 * 1024
	}
	if burst > 8*1024*1024 {
		burst = 8 * 1024 * 1024
	}
	counterExpr := ""
	if counter != "" {
		counterExpr = " counter name " + counter
	}
	return fmt.Sprintf("    meta mark %d limit rate over %d bytes/second burst %d bytes%s drop\n", mark, rate, burst, counterExpr)
}

func applyNftTable(name, script string) error {
	if _, err := exec.LookPath("nft"); err != nil {
		return errors.New("nft command is missing; install nftables")
	}
	checkName := name + "_check"
	checkScript := strings.Replace(script, "table inet "+name, "table inet "+checkName, 1)
	if out, err := runNFT(checkScript, "-c", "-f", "-"); err != nil {
		return fmt.Errorf("invalid nft policy: %w: %s", err, strings.TrimSpace(string(out)))
	}
	// Replace a live table in one transaction, so a failed or timed out
	// update does not delete the previous counters and limits.
	if _, err := runNFT("", "list", "table", "inet", name); err == nil {
		script = "delete table inet " + name + "\n" + script
	}
	if out, err := runNFT(script, "-f", "-"); err != nil {
		return fmt.Errorf("nft apply failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func runNFT(input string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nft", args...)
	cmd.WaitDelay = time.Second
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	return cmd.CombinedOutput()
}

func buildSSHPolicy(users []model.SshUser) (string, string, error) {
	refreshUIDs()
	sort.Slice(users, func(i, j int) bool { return users[i].Id < users[j].Id })
	uids := make([]int, len(users))
	var signature strings.Builder
	for i := range users {
		u := users[i]
		uid, err := userUID(u.Username)
		if err != nil {
			logger.Warningf("ssh-manager: %v", err)
			uids[i] = -1
			continue
		}
		uids[i] = uid
		fmt.Fprintf(&signature, "%d:%d:%t:%d:%d;", u.Id, uid, u.SpeedLimit, u.DownloadMbps, u.UploadMbps)
	}
	sig := fmt.Sprintf("%x", sha256.Sum256([]byte(signature.String())))
	if sig == sshPolicySignature {
		return sig, "", nil
	}
	var declarations, outputRules, inputRules strings.Builder
	for i, uid := range uids {
		if uid < 0 {
			continue
		}
		u := users[i]
		upCounter := sshCounterName(u.Id, "up")
		downCounter := sshCounterName(u.Id, "down")
		mark := sshMark(u.Id)

		fmt.Fprintf(&declarations, "  counter %s {}\n  counter %s {}\n", upCounter, downCounter)
		fmt.Fprintf(&outputRules, "    meta skuid %d meta mark set %d\n", uid, mark)
		fmt.Fprintf(&outputRules, "    meta mark %d ct mark set meta mark counter name %s\n", mark, upCounter)
		if u.SpeedLimit {
			outputRules.WriteString(nftRateRule(mark, u.UploadMbps, ""))
		}
		fmt.Fprintf(&inputRules, "    meta mark %d counter name %s\n", mark, downCounter)
		if u.SpeedLimit {
			inputRules.WriteString(nftRateRule(mark, u.DownloadMbps, ""))
		}
	}

	script := fmt.Sprintf("table inet %s {\n%s  chain output {\n    type filter hook output priority mangle; policy accept;\n%s  }\n  chain prerouting {\n    type filter hook prerouting priority mangle; policy accept;\n    ct mark != 0 meta mark set ct mark\n%s  }\n}\n", sshNftTable, declarations.String(), outputRules.String(), inputRules.String())
	return sig, script, nil
}

func ensureSSHPolicy(users []model.SshUser) bool {
	sig, script, err := buildSSHPolicy(users)
	if err != nil {
		logger.Warningf("ssh-manager: build bandwidth policy: %v", err)
		return false
	}

	if sig == sshPolicySignature {
		return false
	}
	if err := applyNftTable(sshNftTable, script); err != nil {
		logger.Warningf("ssh-manager: bandwidth/traffic policy unavailable: %v", err)
		return false
	}
	sshPolicySignature = sig
	sshLastBytes = map[int]int64{}
	for _, u := range users {
		sshLastBytes[u.Id] = 0
	}
	logger.Infof("ssh-manager: applied traffic and speed policy for %d users", len(users))

	// Tell the shaper whether any SSH user still needs real queueing. Counters
	// are installed for every user, so the presence of the table alone does not
	// imply a rate limit.
	hasSpeedLimit := false
	for i := range users {
		if users[i].SpeedLimit && (users[i].DownloadMbps > 0 || users[i].UploadMbps > 0) {
			hasSpeedLimit = true
			break
		}
	}
	setSshSpeedLimitPresence(hasSpeedLimit)
	return true
}

func parseSSHCounterBytes(raw string) map[int]int64 {
	totals := make(map[int]int64)
	for _, match := range nftCounterPattern.FindAllStringSubmatch(raw, -1) {
		if len(match) != 3 {
			continue
		}
		id, idErr := strconv.Atoi(match[1])
		bytes, bytesErr := strconv.ParseInt(match[2], 10, 64)
		if idErr == nil && bytesErr == nil {
			totals[id] += bytes
		}
	}
	return totals
}

func readAllSSHBytes() (map[int]int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "nft", "list", "table", "inet", sshNftTable).CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("nft counter read timed out: %w", ctx.Err())
	}
	if err != nil {
		return nil, err
	}
	return parseSSHCounterBytes(string(out)), nil
}

func (s *SshManagerService) reconcileUserLimits() {
	sshPollMu.Lock()
	defer sshPollMu.Unlock()
	var users []model.SshUser
	if err := database.GetDB().Omit("password_enc", "note").Find(&users).Error; err != nil {
		logger.Warning("ssh-manager: load users: ", err)
		return
	}
	if len(users) == 0 && sshPolicySignature == "" {
		return
	}
	now := time.Now()
	totals, readErr := readAllSSHBytes()
	// A missing table can be recreated. A transient read failure must not erase counters.
	if readErr != nil && sshPolicySignature != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		out, err := exec.CommandContext(ctx, "nft", "list", "tables").Output()
		cancel()
		if err == nil && !strings.Contains(string(out), "table inet "+sshNftTable) {
			sshPolicySignature = ""
		}
	}
	saved := readErr == nil || sshPolicySignature == ""
	for i := range users {
		u := &users[i]
		if shouldReset(u, now) && (readErr == nil || sshPolicySignature == "") {
			if err := s.resetUsage(u, totals, now); err != nil {
				logger.Warning("ssh reset: ", err)
				saved = false
				continue
			}
		} else if total, found := totals[u.Id]; readErr == nil && found {
			if err := accountSSHBytes(u, total); err != nil {
				saved = false
				logger.Warning("ssh counters: ", err)
			}
		}
		expired := u.ExpiryTime > 0 && now.UnixMilli() >= u.ExpiryTime
		exhausted := u.TrafficLimit > 0 && u.TrafficUsed >= u.TrafficLimit
		if u.Enable && (expired || exhausted) {
			if err := s.setUserState(u.Id, false, exhausted && !expired); err != nil {
				logger.Warning("ssh disable: ", err)
			}
		} else if u.QuotaBlocked && !u.Enable && !expired && !exhausted && u.TrafficUsed == 0 {
			if err := s.setUserState(u.Id, true, false); err != nil {
				logger.Warning("ssh enable: ", err)
			}
		}
	}
	if saved {
		ensureSSHPolicy(users)
	}
}
func accountSSHBytes(u *model.SshUser, total int64) error {
	prev, ok := sshLastBytes[u.Id]
	if ok && total > prev {
		delta := total - prev
		res := database.GetDB().Model(&model.SshUser{}).Where("id=?", u.Id).UpdateColumn("traffic_used", gorm.Expr("traffic_used + ?", delta))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		u.TrafficUsed += delta
	}
	sshLastBytes[u.Id] = total
	return nil
}

func (s *SshManagerService) startLimitRuntime() {
	sshLifecycleMu.Lock()
	defer sshLifecycleMu.Unlock()
	if sshLimitStop != nil {
		return
	}
	sshLimitStop = make(chan struct{})
	stop := sshLimitStop
	sshLimitWG.Add(1)
	go func() {
		defer sshLimitWG.Done()
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		s.reconcileUserLimits()
		for {
			select {
			case <-t.C:
				s.reconcileUserLimits()
			case <-stop:
				return
			}
		}
	}()
}

func stopLimitRuntime() {
	sshLifecycleMu.Lock()
	defer sshLifecycleMu.Unlock()
	if sshLimitStop != nil {
		close(sshLimitStop)
		waitWithTimeout(&sshLimitWG, "ssh limit poller")
		sshLimitStop = nil
	}
}
