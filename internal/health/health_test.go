package health

import (
	"io"
	"log/slog"
	"testing"
)

type testHealthChecker struct {
	live  bool
	ready bool
}

func (c testHealthChecker) IsLive() bool  { return c.live }
func (c testHealthChecker) IsReady() bool { return c.ready }

type testReadinessChecker struct {
	ready bool
}

func (c testReadinessChecker) IsReady() bool { return c.ready }

func TestReadinessDependencyDoesNotAffectLiveness(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	monitor := NewHealthMonitor(logger)
	monitor.RegisterChecker(testHealthChecker{live: true, ready: true})
	monitor.RegisterReadinessChecker(testReadinessChecker{ready: false})

	if !monitor.IsLive() {
		t.Fatal("liveness should depend on the server checker, not readiness-only dependencies")
	}
	if monitor.IsReady() {
		t.Fatal("readiness should fail while a readiness-only dependency is not ready")
	}
}
