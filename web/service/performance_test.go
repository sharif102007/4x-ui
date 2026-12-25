package service

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/sharif102007/4x-ui/v2/database"
	"github.com/sharif102007/4x-ui/v2/database/model"
	"gorm.io/gorm"
)

func TestSSHListConstantQueries(t *testing.T) {
	testDB(t)
	db := database.GetDB()
	s := new(SshManagerService)
	queries, updates := 0, 0
	must(t, db.Callback().Update().Before("gorm:update").Register("audit:update", func(_ *gorm.DB) { updates++ }))
	must(t, db.Callback().Query().Before("gorm:query").Register("audit:query", func(_ *gorm.DB) { queries++ }))
	for i, n := range []int{100, 500} {
		if i > 0 {
			must(t, s.settingService.saveSetting("secret", "replacement-test-secret"))
		}
		enc, err := s.encryptPassword("fixture")
		must(t, err)
		must(t, db.Exec("DELETE FROM ssh_users").Error)
		users := make([]model.SshUser, n)
		for j := range users {
			users[j] = model.SshUser{Username: fmt.Sprintf("fixture%d", j), PasswordEnc: enc}
		}
		must(t, db.CreateInBatches(users, 50).Error)
		queries, updates = 0, 0
		list, err := s.GetUsers()
		must(t, err)
		t.Logf("users=%d queries=%d updates=%d", len(list), queries, updates)
		if len(list) != n || queries != 2 || updates != 0 {
			t.Fatal("unexpected list cost")
		}
		for _, u := range list {
			if u.Password != "fixture" {
				t.Fatal("password round trip failed")
			}
		}
	}
}

func TestUDPGWRejectsPlainListener(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	must(t, err)
	defer ln.Close()
	if udpgwListenerHealthy(ln.Addr().(*net.TCPAddr).Port) {
		t.Fatal("ordinary TCP socket reported healthy")
	}
}

func TestUDPGWLoopback(t *testing.T) {
	bin := os.Getenv("TEST_UDPGW_BINARY")
	if bin == "" {
		t.Skip("optional local BadVPN integration test")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	must(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	must(t, ln.Close())
	cmd := exec.Command(bin, udpgwArgs(port)...)
	must(t, cmd.Start())
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	must(t, waitUdpgwReady(port))
	if !udpgwListenerHealthy(port) {
		t.Fatal("healthy relay rejected")
	}
}

func TestUDPSetupBoundedPipe(t *testing.T) {
	start := time.Now()
	_, err := runUdpSetup(250*time.Millisecond, "sh", "-c", "sleep 4 & wait")
	elapsed := time.Since(start)
	t.Logf("deadline=250ms elapsed=%s", elapsed)
	if err == nil || elapsed > 2*time.Second {
		t.Fatalf("setup not bounded: %v (%v)", elapsed, err)
	}
}
