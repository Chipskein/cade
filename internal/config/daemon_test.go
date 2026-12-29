package config

import (
	"strings"
	"testing"
	"time"
)

func TestDaemonIdleLimitDefaultsToTenMinutes(t *testing.T) {
	if limit := Defaults().Daemon.IdleLimit(); limit != 10*time.Minute {
		t.Fatalf("expected 10 minutes, got %v", limit)
	}
}

func TestNegativeDaemonIdleMinutesAreRejected(t *testing.T) {
	cfg := Defaults()
	cfg.Daemon.IdleMinutes = 0
	if err := cfg.validate(); err != nil {
		t.Fatalf("expected 0 accepted, got %v", err)
	}
	cfg.Daemon.IdleMinutes = -1
	if err := cfg.validate(); err == nil || !strings.Contains(err.Error(), "daemon.idle_minutes is -1") {
		t.Fatalf("expected -1 rejected, got %v", err)
	}
}
