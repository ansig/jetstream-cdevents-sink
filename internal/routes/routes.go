package routes

import (
	"log/slog"
	"net/http"

	"github.com/ansig/jetstream-cdevents-sink/internal/handlers"
	"github.com/ansig/jetstream-cdevents-sink/internal/health"
	"github.com/ansig/jetstream-cdevents-sink/internal/natsx"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func AddCommonRoutes(
	logger *slog.Logger,
	mux *http.ServeMux,
	healthChecker health.HealthChecker,
	promReg *prometheus.Registry,
	natsClient *natsx.Client,
	dlqSubjectRoot string,
) {

	metricsMiddleware := handlers.NewPrometheusMiddleware(promReg, nil)

	healthHandlerManager := handlers.NewHealthHandlerManager(healthChecker)
	mux.Handle("/live", metricsMiddleware.WrapHandler("/live", healthHandlerManager.LivenessHandler()))
	mux.Handle("/ready", metricsMiddleware.WrapHandler("/ready", healthHandlerManager.ReadinessHandler()))
	cdeventsHandlerManager := handlers.NewCDEventsHandlerManager(logger, natsClient, dlqSubjectRoot)
	mux.Handle("/cdevents", metricsMiddleware.WrapHandler("/cdevents", cdeventsHandlerManager.Handler()))
	giteaWebhookHandlerManager := handlers.NewGiteaWebhookHandlerManager(logger, natsClient, dlqSubjectRoot)
	mux.Handle(
		"/webhook/gitea",
		metricsMiddleware.WrapHandler("/webhook/gitea", giteaWebhookHandlerManager.Handler()),
	)

	mux.Handle("/metrics", promhttp.HandlerFor(promReg, promhttp.HandlerOpts{EnableOpenMetrics: true}))
}
