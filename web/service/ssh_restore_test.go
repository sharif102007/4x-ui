package service

import (
	"errors"
	"testing"
	"time"

	"github.com/sharif102007/4x-ui/v2/database/model"
)

func TestRestoredSSHUserDisabled(t *testing.T) {
	now := time.UnixMilli(2_000_000)
	tests := []struct {
		name string
		user model.SshUser
		want bool
	}{
		{name: "enabled unlimited", user: model.SshUser{Enable: true}, want: false},
		{name: "explicitly disabled", user: model.SshUser{Enable: false}, want: true},
		{name: "future expiry", user: model.SshUser{Enable: true, ExpiryTime: now.Add(time.Hour).UnixMilli()}, want: false},
		{name: "expired", user: model.SshUser{Enable: true, ExpiryTime: now.Add(-time.Millisecond).UnixMilli()}, want: true},
		{name: "quota remaining", user: model.SshUser{Enable: true, TrafficLimit: 1000, TrafficUsed: 999}, want: false},
		{name: "quota exhausted", user: model.SshUser{Enable: true, TrafficLimit: 1000, TrafficUsed: 1000}, want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := restoredSSHUserDisabled(&tc.user, now); got != tc.want {
				t.Fatalf("restoredSSHUserDisabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestShouldUpdateSSHPassword(t *testing.T) {
	tests := []struct {
		name       string
		saved      string
		decryptErr error
		submitted  string
		want       bool
	}{
		{name: "empty edit field", saved: "old-pass", submitted: "", want: false},
		{name: "same displayed password", saved: "old-pass", submitted: "old-pass", want: false},
		{name: "changed password", saved: "old-pass", submitted: "new-pass", want: true},
		{name: "replace undecryptable password", decryptErr: errors.New("decrypt failed"), submitted: "new-pass", want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldUpdateSSHPassword(tc.saved, tc.decryptErr, tc.submitted); got != tc.want {
				t.Fatalf("shouldUpdateSSHPassword() = %v, want %v", got, tc.want)
			}
		})
	}
}
