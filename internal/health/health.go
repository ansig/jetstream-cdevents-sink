package health

import (
	"log/slog"
	"sync"
)

type HealthChecker interface {
	LivenessChecker
	ReadinessChecker
}

type LivenessChecker interface {
	IsLive() bool
}

type ReadinessChecker interface {
	IsReady() bool
}

type HealthMonitor struct {
	livenessCheckers  []LivenessChecker
	readinessCheckers []ReadinessChecker
	checkersMu        sync.RWMutex
	logger            *slog.Logger
}

func NewHealthMonitor(logger *slog.Logger) *HealthMonitor {
	return &HealthMonitor{
		livenessCheckers:  make([]LivenessChecker, 0),
		readinessCheckers: make([]ReadinessChecker, 0),
		logger:            logger,
	}
}

func (hm *HealthMonitor) RegisterChecker(checker HealthChecker) {
	hm.checkersMu.Lock()
	defer hm.checkersMu.Unlock()
	hm.livenessCheckers = append(hm.livenessCheckers, checker)
	hm.readinessCheckers = append(hm.readinessCheckers, checker)
}

func (hm *HealthMonitor) RegisterReadinessChecker(checker ReadinessChecker) {
	hm.checkersMu.Lock()
	defer hm.checkersMu.Unlock()
	hm.readinessCheckers = append(hm.readinessCheckers, checker)
}

func (hm *HealthMonitor) IsLive() bool {

	hm.checkersMu.RLock()
	checkers := make([]LivenessChecker, len(hm.livenessCheckers))
	copy(checkers, hm.livenessCheckers)
	hm.checkersMu.RUnlock()

	for _, c := range checkers {
		if !c.IsLive() {
			hm.logger.Error("Liveness check failed", "checker", c)
			return false
		}
	}
	return true
}

func (hm *HealthMonitor) IsReady() bool {

	hm.checkersMu.RLock()
	checkers := make([]ReadinessChecker, len(hm.readinessCheckers))
	copy(checkers, hm.readinessCheckers)
	hm.checkersMu.RUnlock()

	for _, c := range checkers {
		if !c.IsReady() {
			hm.logger.Error("Readiness check failed", "checker", c)
			return false
		}
	}
	return true
}
