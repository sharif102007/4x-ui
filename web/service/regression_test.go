package service

import (
	"context"
	"database/sql"
	"github.com/sharif102007/4x-ui/v2/database"
	"github.com/sharif102007/4x-ui/v2/database/model"
	"github.com/sharif102007/4x-ui/v2/xray"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testDB(t *testing.T) {
	t.Helper()
	if err := database.InitDB(filepath.Join(t.TempDir(), "test.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.CloseDB(); isNeedXrayRestart.Store(false); dirtyRuntime.Store(false) })
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func TestSnapshotAndConnections(t *testing.T) {
	testDB(t)
	db := database.GetDB()
	pool, err := db.DB()
	must(t, err)
	ctx := context.Background()
	var connections []*sql.Conn
	for i := 0; i < 4; i++ {
		c, err := pool.Conn(ctx)
		must(t, err)
		connections = append(connections, c)
		defer c.Close()
		for k, want := range map[string]int{"cache_size": -8192, "temp_store": 1, "foreign_keys": 1} {
			var got int
			must(t, c.QueryRowContext(ctx, "PRAGMA "+k).Scan(&got))
			if got != want {
				t.Fatalf("%s=%d", k, got)
			}
		}
	}
	for _, c := range connections[1:] {
		c.Close()
	}
	c := connections[0]
	_, err = c.ExecContext(ctx, "BEGIN DEFERRED")
	must(t, err)
	defer c.ExecContext(ctx, "ROLLBACK")
	var count int
	must(t, c.QueryRowContext(ctx, "SELECT count(*) FROM settings").Scan(&count))
	must(t, db.Create(&model.Setting{Key: "snapshot", Value: "included"}).Error)
	f, cleanup, err := database.Snapshot()
	must(t, err)
	defer cleanup()
	data, err := os.ReadFile(f.Name())
	must(t, err)
	copyPath := filepath.Join(t.TempDir(), "copy.db")
	must(t, os.WriteFile(copyPath, data, 0600))
	must(t, database.ValidateSQLiteDB(copyPath))
	snapshot, err := sql.Open("sqlite3", copyPath)
	must(t, err)
	defer snapshot.Close()
	must(t, snapshot.QueryRow("select count(*) from settings where key='snapshot'").Scan(&count))
	if count != 1 {
		t.Fatal("snapshot missed WAL write")
	}
}
func TestSharedTrafficResetAndRetry(t *testing.T) {
	testDB(t)
	db := database.GetDB()
	svc := new(InboundService)
	in := model.Inbound{Tag: "a", Enable: true, Settings: `{"clients":[{"email":"alpha10","subId":"shared","limitIp":3},{"email":"alpha1","subId":"shared","limitIp":1}]}`}
	must(t, db.Create(&in).Error)
	for _, e := range []string{"alpha1", "alpha10"} {
		must(t, db.Create(&xray.ClientTraffic{Email: e, InboundId: in.Id, Down: 100, Enable: true}).Error)
	}
	limits, err := ClientIPLimits()
	must(t, err)
	if limits["alpha1"] != 1 || limits["alpha10"] != 3 {
		t.Fatal(limits)
	}
	samples := []*xray.ClientTraffic{{Email: "alpha10", Down: 10}, {Email: "alpha1", Down: 20}}
	must(t, db.Exec("CREATE TRIGGER fail BEFORE UPDATE ON client_traffics BEGIN SELECT RAISE(ABORT,'forced'); END").Error)
	if err, _ := svc.AddTraffic(nil, samples); err == nil {
		t.Fatal("lost database error")
	}
	must(t, db.Exec("DROP TRIGGER fail").Error)
	err, _ = svc.AddTraffic(nil, samples)
	must(t, err)
	check := func(a, b int64) {
		t.Helper()
		var rows []xray.ClientTraffic
		must(t, db.Order("id").Find(&rows).Error)
		if len(rows) != 2 || rows[0].Down != a || rows[1].Down != b {
			t.Fatal(rows)
		}
	}
	check(130, 130)
	must(t, svc.ResetClientTrafficByEmail("alpha1"))
	check(0, 0)
	must(t, db.Create(&model.Setting{Key: "subSyncEnable", Value: "false"}).Error)
	err, _ = svc.AddTraffic(nil, samples)
	must(t, err)
	check(20, 10)
	must(t, db.Model(&in).Updates(map[string]any{"enable": false, "quota_blocked": true}).Error)
	must(t, svc.PeriodicReset(in.Id))
	check(0, 0)
	var reloaded model.Inbound
	must(t, db.First(&reloaded, in.Id).Error)
	if !reloaded.Enable || reloaded.QuotaBlocked || !isNeedXrayRestart.Load() {
		t.Fatal("quota reset did not restore runtime state")
	}
	must(t, db.Model(&in).Update("enable", false).Error)
	must(t, svc.PeriodicReset(in.Id))
	must(t, db.First(&reloaded, in.Id).Error)
	if reloaded.Enable {
		t.Fatal("manual disable lost")
	}
}
func TestRenewShadowsocksAndLimitChanges(t *testing.T) {
	testDB(t)
	db := database.GetDB()
	svc := new(InboundService)
	in := model.Inbound{Tag: "ss", Enable: true, Protocol: model.Shadowsocks, Settings: `{"method":"aes-128-gcm","clients":[{"email":"test","enable":true,"method":"aes-128-gcm","reset":1}]}`}
	must(t, db.Create(&in).Error)
	now := time.Now().UnixMilli()
	row := xray.ClientTraffic{Email: "test", InboundId: in.Id, Down: 12, Reset: 1, ExpiryTime: now - 5000}
	must(t, db.Create(&row).Error)
	err, restart := svc.AddTraffic(nil, nil)
	must(t, err)
	if !restart {
		t.Fatal("renewal should reconcile")
	}
	must(t, db.First(&row, row.Id).Error)
	if !row.Enable || row.Down != 0 || row.ExpiryTime <= now {
		t.Fatal(row)
	}
	limited := in
	limited.Settings = `{"clients":[{"email":"test","enable":true,"speedLimit":true,"downloadMbps":10}]}`
	if !svc.limitsChanged(&in, &limited) || !svc.limitsChanged(&limited, &in) || svc.limitsChanged(&limited, &limited) {
		t.Fatal("limit change detection")
	}
}
func TestSSHCountersAndExpiry(t *testing.T) {
	testDB(t)
	db := database.GetDB()
	u := model.SshUser{Username: "sample", TrafficUsed: 30}
	must(t, db.Create(&u).Error)
	sshLastBytes = map[int]int64{u.Id: 100, 44: 90}
	defer func() { sshLastBytes = map[int]int64{} }()
	must(t, db.Exec("CREATE TRIGGER fail BEFORE UPDATE ON ssh_users BEGIN SELECT RAISE(ABORT,'forced'); END").Error)
	if accountSSHBytes(&u, 120) == nil || sshLastBytes[u.Id] != 100 {
		t.Fatal("advanced after failed write")
	}
	must(t, db.Exec("DROP TRIGGER fail").Error)
	must(t, accountSSHBytes(&u, 150))
	if u.TrafficUsed != 80 {
		t.Fatal(u.TrafficUsed)
	}
	must(t, new(SshManagerService).resetUsage(&u, map[int]int64{u.Id: 155}, time.Now()))
	if u.TrafficUsed != 0 || sshLastBytes[44] != 90 || sshLastBytes[u.Id] != 155 {
		t.Fatal(sshLastBytes)
	}
	for _, ms := range []int64{1798653600000, 1798675200000} {
		if msToChageDate(ms) != "2026-12-31" {
			t.Fatal(msToChageDate(ms))
		}
	}
}

func TestCertificateTransaction(t *testing.T) {
	testDB(t)
	db := database.GetDB()
	s := new(SettingService)
	must(t, s.SetCertificatePair("old-cert", "old-key"))
	must(t, db.Exec("CREATE TRIGGER fail_key BEFORE UPDATE ON settings WHEN NEW.key='webKeyFile' BEGIN SELECT RAISE(ABORT,'forced'); END").Error)
	if s.SetCertificatePair("new-cert", "new-key") == nil {
		t.Fatal("missing database failure")
	}
	cert, err := s.GetCertFile()
	must(t, err)
	key, err := s.GetKeyFile()
	must(t, err)
	if cert != "old-cert" || key != "old-key" {
		t.Fatal("partial certificate update")
	}
}
