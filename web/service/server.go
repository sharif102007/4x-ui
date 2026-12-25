package service

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sharif102007/4x-ui/v2/config"
	"github.com/sharif102007/4x-ui/v2/database"
	"github.com/sharif102007/4x-ui/v2/logger"
	"github.com/sharif102007/4x-ui/v2/util/common"
	"github.com/sharif102007/4x-ui/v2/util/sys"
	"github.com/sharif102007/4x-ui/v2/xray"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	"github.com/shirou/gopsutil/v4/net"
)

type ProcessState string

const (
	Running ProcessState = "running"
	Stop    ProcessState = "stop"
	Error   ProcessState = "error"
)

type Status struct {
	socketSample time.Time
	T            time.Time `json:"-"`
	Cpu          float64   `json:"cpu"`
	CpuCores     int       `json:"cpuCores"`
	LogicalPro   int       `json:"logicalPro"`
	CpuSpeedMhz  float64   `json:"cpuSpeedMhz"`
	Mem          struct {
		Current uint64 `json:"current"`
		Total   uint64 `json:"total"`
	} `json:"mem"`
	Swap struct {
		Current uint64 `json:"current"`
		Total   uint64 `json:"total"`
	} `json:"swap"`
	Disk struct {
		Current uint64 `json:"current"`
		Total   uint64 `json:"total"`
	} `json:"disk"`
	Xray struct {
		State    ProcessState `json:"state"`
		ErrorMsg string       `json:"errorMsg"`
		Version  string       `json:"version"`
	} `json:"xray"`
	Uptime   uint64    `json:"uptime"`
	Loads    []float64 `json:"loads"`
	TcpCount int       `json:"tcpCount"`
	UdpCount int       `json:"udpCount"`
	NetIO    struct {
		Up   uint64 `json:"up"`
		Down uint64 `json:"down"`
	} `json:"netIO"`
	NetTraffic struct {
		Sent uint64 `json:"sent"`
		Recv uint64 `json:"recv"`
	} `json:"netTraffic"`
	PublicIP struct {
		IPv4 string `json:"ipv4"`
		IPv6 string `json:"ipv6"`
	} `json:"publicIP"`
	AppStats struct {
		XrayMem    uint64 `json:"xrayMem"`
		Heap       uint64 `json:"heap"`
		Goroutines int    `json:"goroutines"`
		Threads    uint32 `json:"threads"`
		Mem        uint64 `json:"mem"`
		Uptime     uint64 `json:"uptime"`
	} `json:"appStats"`
}

type Release struct {
	TagName string `json:"tag_name"`
}

type ServerService struct {
	xrayService    XrayService
	inboundService InboundService
}

var publicIPCache struct {
	sync.Mutex
	v4, v6 string
	next   time.Time
}

func cachedPublicIPs() (string, string) {
	c := &publicIPCache
	c.Lock()
	defer c.Unlock()
	if time.Now().After(c.next) {
		c.next = time.Now().Add(30 * time.Minute)
		go func() {
			a, b := getPublicIP("https://api.ipify.org"), getPublicIP("https://api6.ipify.org")
			c.Lock()
			defer c.Unlock()
			if a != "N/A" {
				c.v4 = a
			}
			if b != "N/A" {
				c.v6 = b
			}
			if a == "N/A" && b == "N/A" {
				c.next = time.Now().Add(time.Minute)
			}
		}()
	}
	return c.v4, c.v6
}
func getPublicIP(url string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return "N/A"
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "N/A"
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return "N/A"
	}
	ip, err := io.ReadAll(io.LimitReader(resp.Body, 64))
	if err != nil {
		return "N/A"
	}

	ipString := strings.TrimSpace(string(ip))
	if ipString == "" {
		return "N/A"
	}

	return ipString
}

func procUsage(pid int) (uint64, uint32) {
	if pid <= 0 {
		return 0, 0
	}
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	if err != nil {
		return 0, 0
	}
	var rss uint64
	var threads uint32
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			fmt.Sscanf(line, "VmRSS: %d", &rss)
		}
		if strings.HasPrefix(line, "Threads:") {
			fmt.Sscanf(line, "Threads: %d", &threads)
		}
	}
	return rss * 1024, threads
}

var processorInfo struct {
	sync.Mutex
	next  time.Time
	cores int
	mhz   float64
}

func readProcessorInfo() (int, float64) {
	c := &processorInfo
	c.Lock()
	defer c.Unlock()
	if time.Now().After(c.next) {
		c.next = time.Now().Add(time.Minute)
		if n, err := cpu.Counts(false); err == nil {
			c.cores = n
		}
		if info, err := cpu.Info(); err == nil && len(info) > 0 {
			c.mhz = info[0].Mhz
		}
	}
	return c.cores, c.mhz
}

func (s *ServerService) GetStatus(lastStatus *Status) *Status {
	now := time.Now()
	status := &Status{
		T: now,
	}

	percents, err := cpu.Percent(0, false)
	if err != nil {
		logger.Warning("get cpu percent failed:", err)
	} else if len(percents) > 0 {
		status.Cpu = percents[0]
	}

	status.CpuCores, status.CpuSpeedMhz = readProcessorInfo()
	status.LogicalPro = runtime.NumCPU()

	upTime, err := host.Uptime()
	if err != nil {
		logger.Warning("get uptime failed:", err)
	} else {
		status.Uptime = upTime
	}

	memInfo, err := mem.VirtualMemory()
	if err != nil {
		logger.Warning("get virtual memory failed:", err)
	} else {
		status.Mem.Current = memInfo.Used
		status.Mem.Total = memInfo.Total
	}

	swapInfo, err := mem.SwapMemory()
	if err != nil {
		logger.Warning("get swap memory failed:", err)
	} else {
		status.Swap.Current = swapInfo.Used
		status.Swap.Total = swapInfo.Total
	}

	distInfo, err := disk.Usage("/")
	if err != nil {
		logger.Warning("get dist usage failed:", err)
	} else {
		status.Disk.Current = distInfo.Used
		status.Disk.Total = distInfo.Total
	}

	avgState, err := load.Avg()
	if err != nil {
		logger.Warning("get load avg failed:", err)
	} else {
		status.Loads = []float64{avgState.Load1, avgState.Load5, avgState.Load15}
	}

	ioStats, err := net.IOCounters(false)
	if err != nil {
		logger.Warning("get io counters failed:", err)
	} else if len(ioStats) > 0 {
		ioStat := ioStats[0]
		status.NetTraffic.Sent = ioStat.BytesSent
		status.NetTraffic.Recv = ioStat.BytesRecv

		if lastStatus != nil && now.After(lastStatus.T) && ioStat.BytesSent >= lastStatus.NetTraffic.Sent && ioStat.BytesRecv >= lastStatus.NetTraffic.Recv {
			duration := now.Sub(lastStatus.T)
			seconds := float64(duration) / float64(time.Second)
			up := uint64(float64(status.NetTraffic.Sent-lastStatus.NetTraffic.Sent) / seconds)
			down := uint64(float64(status.NetTraffic.Recv-lastStatus.NetTraffic.Recv) / seconds)
			status.NetIO.Up = up
			status.NetIO.Down = down
		}
	} else {
		logger.Warning("can not find io counters")
	}

	// Walking every socket is expensive on busy hosts. Keep an independent sample time.
	if lastStatus != nil && now.Sub(lastStatus.socketSample) < 10*time.Second {
		status.TcpCount, status.UdpCount, status.socketSample = lastStatus.TcpCount, lastStatus.UdpCount, lastStatus.socketSample
	} else {
		status.socketSample = now
		status.TcpCount, _ = sys.GetTCPCount()
		status.UdpCount, _ = sys.GetUDPCount()
	}

	status.PublicIP.IPv4, status.PublicIP.IPv6 = cachedPublicIPs()
	if s.xrayService.IsXrayRunning() {
		status.Xray.State = Running
		status.Xray.ErrorMsg = ""
	} else {
		err := s.xrayService.GetXrayErr()
		if err != nil {
			status.Xray.State = Error
		} else {
			status.Xray.State = Stop
		}
		status.Xray.ErrorMsg = s.xrayService.GetXrayResult()
	}
	status.Xray.Version = s.xrayService.GetXrayVersion()
	samples := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(samples)
	status.AppStats.Heap = samples[0].Value.Uint64()
	status.AppStats.Goroutines = runtime.NumGoroutine()
	status.AppStats.Mem, status.AppStats.Threads = procUsage(os.Getpid())
	p := currentProcess()
	if p != nil {
		status.AppStats.XrayMem, _ = procUsage(p.PID())
	}
	if p != nil && p.IsRunning() {
		status.AppStats.Uptime = p.GetUptime()
	} else {
		status.AppStats.Uptime = 0
	}

	return status
}

func (s *ServerService) GetXrayVersions() ([]string, error) {
	const XrayURL = "https://api.github.com/repos/XTLS/Xray-core/releases"
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Get(XrayURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release lookup: %s", resp.Status)
	}
	var releases []Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&releases); err != nil {
		return nil, err
	}

	var versions []string
	for _, release := range releases {
		tagVersion := strings.TrimPrefix(release.TagName, "v")
		tagParts := strings.Split(tagVersion, ".")
		if len(tagParts) != 3 {
			continue
		}

		major, err1 := strconv.Atoi(tagParts[0])
		minor, err2 := strconv.Atoi(tagParts[1])
		patch, err3 := strconv.Atoi(tagParts[2])
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}

		if (major == 1 && minor == 8 && patch == 24) ||
			(major >= 25) {
			versions = append(versions, release.TagName)
		}
	}
	return versions, nil
}

func (s *ServerService) StopXrayService() (string error) {
	err := s.xrayService.StopXray()
	if err != nil {
		logger.Error("stop xray failed:", err)
		return err
	}

	return nil
}

func (s *ServerService) RestartXrayService() error {
	return s.xrayService.RestartXray(true)
}

func (s *ServerService) downloadXRay(version string) (string, error) {
	osName := runtime.GOOS
	arch := runtime.GOARCH

	switch osName {
	case "darwin":
		osName = "macos"
	}

	switch arch {
	case "amd64":
		arch = "64"
	case "arm64":
		arch = "arm64-v8a"
	case "armv7":
		arch = "arm32-v7a"
	case "armv6":
		arch = "arm32-v6"
	case "armv5":
		arch = "arm32-v5"
	case "386":
		arch = "32"
	case "s390x":
		arch = "s390x"
	}

	fileName := fmt.Sprintf("Xray-%s-%s.zip", osName, arch)
	url := fmt.Sprintf("https://github.com/XTLS/Xray-core/releases/download/%s/%s", version, fileName)
	resp, err := (&http.Client{Timeout: 3 * time.Minute}).Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download Xray: %s", resp.Status)
	}
	os.Remove(fileName)
	file, err := os.Create(fileName)
	if err != nil {
		return "", err
	}
	defer file.Close()

	_, err = io.Copy(file, resp.Body)
	if err != nil {
		return "", err
	}

	return fileName, nil
}

func (s *ServerService) UpdateXray(version string) error {
	zipFileName, err := s.downloadXRay(version)
	if err != nil {
		return err
	}

	zipFile, err := os.Open(zipFileName)
	if err != nil {
		return err
	}
	defer func() {
		zipFile.Close()
		os.Remove(zipFileName)
	}()

	stat, err := zipFile.Stat()
	if err != nil {
		return err
	}
	reader, err := zip.NewReader(zipFile, stat.Size())
	if err != nil {
		return err
	}

	s.xrayService.StopXray()
	defer func() {
		err := s.xrayService.RestartXray(true)
		if err != nil {
			logger.Error("start xray failed:", err)
		}
	}()

	copyZipFile := func(zipName string, fileName string) error {
		zipFile, err := reader.Open(zipName)
		if err != nil {
			return err
		}
		os.Remove(fileName)
		file, err := os.OpenFile(fileName, os.O_CREATE|os.O_RDWR|os.O_TRUNC, fs.ModePerm)
		if err != nil {
			return err
		}
		defer file.Close()
		_, err = io.Copy(file, zipFile)
		return err
	}

	err = copyZipFile("xray", xray.GetBinaryPath())
	if err != nil {
		return err
	}

	return nil
}

func (s *ServerService) GetLogs(count string, level string, syslog string) []string {
	c, _ := strconv.Atoi(count)
	var lines []string

	if syslog == "true" {
		cmdArgs := []string{"journalctl", "-u", "x-ui", "--no-pager", "-n", count, "-p", level}
		// Run the command
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
		cmd.WaitDelay = time.Second
		var out bytes.Buffer
		cmd.Stdout = &out
		err := cmd.Run()
		if err != nil {
			return []string{"Failed to run journalctl command!"}
		}
		lines = strings.Split(out.String(), "\n")
	} else {
		lines = logger.GetLogs(c, level)
	}

	return lines
}

func (s *ServerService) GetConfigJson() (interface{}, error) {
	config, err := s.xrayService.GetXrayConfig()
	if err != nil {
		return nil, err
	}
	contents, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}

	var jsonData interface{}
	err = json.Unmarshal(contents, &jsonData)
	if err != nil {
		return nil, err
	}

	return jsonData, nil
}

func (s *ServerService) ImportDB(file multipart.File) error {
	database.RestoreGate.Lock()
	defer database.RestoreGate.Unlock()
	// Validate the upload before stopping any runtime service.
	isValidDb, err := database.IsSQLiteDB(file)
	if err != nil {
		return common.NewErrorf("Error checking db file format: %v", err)
	}
	if !isValidDb {
		return common.NewError("Invalid db file format")
	}
	if _, err = file.Seek(0, 0); err != nil {
		return common.NewErrorf("Error resetting file reader: %v", err)
	}

	dbPath := config.GetDBPath()
	tempPath := dbPath + ".temp"
	fallbackPath := dbPath + ".backup"
	removeSQLiteSidecars := func(path string) {
		_ = os.Remove(path + "-wal")
		_ = os.Remove(path + "-shm")
	}

	_ = os.Remove(tempPath)
	removeSQLiteSidecars(tempPath)
	tempFile, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return common.NewErrorf("Error creating temporary db file: %v", err)
	}
	defer func() {
		if tempFile != nil {
			_ = tempFile.Close()
		}
		_ = os.Remove(tempPath)
	}()
	if _, err = io.Copy(tempFile, file); err != nil {
		return common.NewErrorf("Error saving db: %v", err)
	}
	if err = tempFile.Sync(); err != nil {
		return common.NewErrorf("Error syncing temporary db file: %v", err)
	}
	if err = tempFile.Close(); err != nil {
		return common.NewErrorf("Error closing temporary db file: %v", err)
	}
	tempFile = nil
	defer removeSQLiteSidecars(tempPath)
	if err = database.ValidateSQLiteDB(tempPath); err != nil {
		return common.NewErrorf("Invalid or corrupt db file: %v", err)
	}

	// Flush the current WAL before moving the live DB. SSH state restoration is
	// host-side, so stop its poller/gateways while the global DB handle changes.
	if err = database.Checkpoint(); err != nil {
		return common.NewErrorf("Error checkpointing current database: %v", err)
	}
	sshService := SshManagerService{}
	sshRuntimeStopped := runtime.GOOS == "linux"
	if sshRuntimeStopped {
		sshService.StopRuntime()
	}
	if errStop := s.StopXrayService(); errStop != nil {
		if sshRuntimeStopped {
			sshService.InitRuntime()
		}
		return fmt.Errorf("stop xray before restore: %w", errStop)
	}
	if err = database.CloseDB(); err != nil {
		if sshRuntimeStopped {
			sshService.InitRuntime()
		}
		_ = s.RestartXrayService()
		return common.NewErrorf("Error closing existing DB before replacement: %v", err)
	}
	removeSQLiteSidecars(dbPath)

	_ = os.Remove(fallbackPath)
	removeSQLiteSidecars(fallbackPath)
	if err = os.Rename(dbPath, fallbackPath); err != nil {
		_ = database.InitDB(dbPath)
		if sshRuntimeStopped {
			sshService.InitRuntime()
		}
		_ = s.RestartXrayService()
		return common.NewErrorf("Error backing up current db file: %v", err)
	}

	// rollback restores both the previous SQLite DB and the previous Linux SSH
	// accounts. This is important because a failed imported backup may already
	// have recreated/deleted users before a later runtime check fails.
	rollback := func(cause error) error {
		logger.Warningf("DB import failed after activation, rolling back: %v", cause)
		_ = database.CloseDB()
		_ = os.Remove(dbPath)
		removeSQLiteSidecars(dbPath)
		if rerr := os.Rename(fallbackPath, dbPath); rerr != nil {
			return common.NewErrorf("%v; additionally failed to restore previous database: %v", cause, rerr)
		}
		if rerr := database.InitDB(dbPath); rerr != nil {
			return common.NewErrorf("%v; previous database file restored but failed to reopen: %v", cause, rerr)
		}
		s.inboundService.MigrateDB()
		var recoveryErrs []string
		if sshRuntimeStopped {
			if rerr := sshService.ReconcileUsers(true); rerr != nil {
				recoveryErrs = append(recoveryErrs, "SSH users: "+rerr.Error())
			}
			if rerr := sshService.Reconcile(); rerr != nil {
				recoveryErrs = append(recoveryErrs, "SSH runtime: "+rerr.Error())
			}
			sshService.startLimitRuntime()
		}
		if rerr := s.RestartXrayService(); rerr != nil {
			recoveryErrs = append(recoveryErrs, "Xray: "+rerr.Error())
		}
		if len(recoveryErrs) > 0 {
			return common.NewErrorf("%v; rollback completed with recovery warning(s): %s", cause, strings.Join(recoveryErrs, "; "))
		}
		return common.NewErrorf("%v; previous database and SSH state restored", cause)
	}

	if err = os.Rename(tempPath, dbPath); err != nil {
		return rollback(common.NewErrorf("Error moving imported db file: %v", err))
	}
	if err = database.InitDB(dbPath); err != nil {
		return rollback(common.NewErrorf("Error migrating imported db: %v", err))
	}
	s.inboundService.MigrateDB()

	// Recreate/synchronise Linux users from encrypted ssh_users rows, remove
	// stale panel-managed accounts not present in the restored backup, then
	// rebuild the existing SSH inbound/UDPGW and bandwidth runtime.
	if sshRuntimeStopped {
		if err = sshService.RestoreAfterDBImport(); err != nil {
			return rollback(common.NewErrorf("Imported DB SSH restore failed: %v", err))
		}
	}
	if err = s.RestartXrayService(); err != nil {
		return rollback(common.NewErrorf("Imported DB but failed to start Xray: %v", err))
	}
	if sshRuntimeStopped {
		sshService.startLimitRuntime()
	}

	if err = os.Remove(fallbackPath); err != nil && !os.IsNotExist(err) {
		logger.Warningf("Imported DB successfully but failed to remove fallback file: %v", err)
	}
	removeSQLiteSidecars(fallbackPath)
	return nil
}

func (s *ServerService) GetNewX25519Cert() (interface{}, error) {
	// Run the command
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, xray.GetBinaryPath(), "x25519")
	cmd.WaitDelay = time.Second
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return nil, err
	}

	lines := strings.Split(out.String(), "\n")

	privateKeyLine := strings.Split(lines[0], ":")
	publicKeyLine := strings.Split(lines[1], ":")

	privateKey := strings.TrimSpace(privateKeyLine[1])
	publicKey := strings.TrimSpace(publicKeyLine[1])

	keyPair := map[string]interface{}{
		"privateKey": privateKey,
		"publicKey":  publicKey,
	}

	return keyPair, nil
}
