package handlers

import (
	"net/http"

	"github.com/ansig/jetstream-cdevents-sink/internal/health"
)

type HealthHandlerManager interface {
	LivenessHandler() http.Handler
	ReadinessHandler() http.Handler
}

type healthHandlerManager struct {
	checker health.HealthChecker
}

func NewHealthHandlerManager(checker health.HealthChecker) *healthHandlerManager {
	return &healthHandlerManager{checker: checker}
}

func (h *healthHandlerManager) LivenessHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handleStatusRequest(w, r, h.checker.IsLive)
	})
}

func (h *healthHandlerManager) ReadinessHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handleStatusRequest(w, r, h.checker.IsReady)
	})
}

func handleStatusRequest(w http.ResponseWriter, r *http.Request, statusOk func() bool) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if statusOk() {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	} else {
		w.WriteHeader(http.StatusServiceUnavailable)
	}
}
