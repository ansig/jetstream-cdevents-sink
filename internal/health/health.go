package health

import (
	"log/slog"
	"sync"
)

type HealthChecker interface {
	IsLive() bool
	IsReady() bool
}

type HealthMonitor struct {
	checkers   []HealthChecker
	checkersMu sync.RWMutex
	logger     *slog.Logger
}

func NewHealthMonitor(logger *slog.Logger) *HealthMonitor {
	return &HealthMonitor{
		checkers: make([]HealthChecker, 0),
		logger:   logger,
	}
}

func (hm *HealthMonitor) RegisterChecker(checker HealthChecker) {
	hm.checkersMu.Lock()
	defer hm.checkersMu.Unlock()
	hm.checkers = append(hm.checkers, checker)
}

func (hm *HealthMonitor) IsLive() bool {

	hm.checkersMu.RLock()
	checkers := make([]HealthChecker, len(hm.checkers))
	copy(checkers, hm.checkers)
	hm.checkersMu.RUnlock()

	for _, c := range checkers {
		if !c.IsLive() {
			hm.logger.Error("Liveness check failed for: %+v")
			return false
		}
	}
	return true
}

func (hm *HealthMonitor) IsReady() bool {

	hm.checkersMu.RLock()
	checkers := make([]HealthChecker, len(hm.checkers))
	copy(checkers, hm.checkers)
	hm.checkersMu.RUnlock()

	hm.checkersMu.Lock()
	defer hm.checkersMu.Unlock()
	for _, c := range checkers {
		if !c.IsReady() {
			hm.logger.Error("Readiness check failed", "checker", c)
			return false
		}
	}
	return true
}
