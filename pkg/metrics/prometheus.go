package metrics

import (
	"context"
	"strconv"
	"time"

	pb "devmetrics/proto"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/sirupsen/logrus"
)

// PrometheusExporter exports DevMetrics data to Prometheus
type PrometheusExporter struct {
	logger *logrus.Logger

	// Prometheus metrics
	metricsRecordedTotal prometheus.CounterVec
	metricsQueryTotal    prometheus.CounterVec
	metricsStorageErrors prometheus.CounterVec
	grpcRequestDuration  prometheus.HistogramVec
	grpcRequestsTotal    prometheus.CounterVec

	// Business metrics
	prReviewTime        prometheus.GaugeVec
	prMergeTime         prometheus.GaugeVec
	buildDuration       prometheus.GaugeVec
	buildSuccessRate    prometheus.GaugeVec
	deploymentFrequency prometheus.CounterVec
	issueResolutionTime prometheus.GaugeVec
	commitFrequency     prometheus.CounterVec
}

// NewPrometheusExporter creates a new Prometheus exporter
func NewPrometheusExporter(logger *logrus.Logger) *PrometheusExporter {
	pe := &PrometheusExporter{
		logger: logger,
	}

	pe.initializeMetrics()
	return pe
}

func (pe *PrometheusExporter) initializeMetrics() {
	// System metrics
	pe.metricsRecordedTotal = *promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "devmetrics_recorded_total",
			Help: "Total number of metrics recorded",
		},
		[]string{"type", "source", "team"},
	)

	pe.metricsQueryTotal = *promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "devmetrics_queries_total",
			Help: "Total number of metric queries",
		},
		[]string{"status"},
	)

	pe.metricsStorageErrors = *promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "devmetrics_storage_errors_total",
			Help: "Total number of storage errors",
		},
		[]string{"operation", "error_type"},
	)

	pe.grpcRequestDuration = *promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "devmetrics_grpc_request_duration_seconds",
			Help:    "Duration of gRPC requests in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "status"},
	)

	pe.grpcRequestsTotal = *promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "devmetrics_grpc_requests_total",
			Help: "Total number of gRPC requests",
		},
		[]string{"method", "status"},
	)

	// Business metrics
	pe.prReviewTime = *promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "devmetrics_pr_review_time_seconds",
			Help: "Pull request review time in seconds",
		},
		[]string{"repo", "author", "team"},
	)

	pe.prMergeTime = *promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "devmetrics_pr_merge_time_seconds",
			Help: "Pull request merge time in seconds",
		},
		[]string{"repo", "author", "team"},
	)

	pe.buildDuration = *promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "devmetrics_build_duration_seconds",
			Help: "Build duration in seconds",
		},
		[]string{"project", "branch", "status", "source"},
	)

	pe.buildSuccessRate = *promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "devmetrics_build_success_rate",
			Help: "Build success rate (1 for success, 0 for failure)",
		},
		[]string{"project", "branch", "source"},
	)

	pe.deploymentFrequency = *promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "devmetrics_deployments_total",
			Help: "Total number of deployments",
		},
		[]string{"environment", "service", "team"},
	)

	pe.issueResolutionTime = *promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "devmetrics_issue_resolution_time_seconds",
			Help: "Issue resolution time in seconds",
		},
		[]string{"repo", "assignee", "priority"},
	)

	pe.commitFrequency = *promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "devmetrics_commits_total",
			Help: "Total number of commits",
		},
		[]string{"repo", "author", "date"},
	)
}

// RecordMetricRecorded records that a metric was recorded
func (pe *PrometheusExporter) RecordMetricRecorded(metricType, source, team string) {
	pe.metricsRecordedTotal.WithLabelValues(metricType, source, team).Inc()
}

// RecordMetricQuery records that a metric query was made
func (pe *PrometheusExporter) RecordMetricQuery(status string) {
	pe.metricsQueryTotal.WithLabelValues(status).Inc()
}

// RecordStorageError records a storage error
func (pe *PrometheusExporter) RecordStorageError(operation, errorType string) {
	pe.metricsStorageErrors.WithLabelValues(operation, errorType).Inc()
}

// RecordGRPCRequest records gRPC request metrics
func (pe *PrometheusExporter) RecordGRPCRequest(method, status string, duration time.Duration) {
	pe.grpcRequestsTotal.WithLabelValues(method, status).Inc()
	pe.grpcRequestDuration.WithLabelValues(method, status).Observe(duration.Seconds())
}

// RecordBusinessMetric records business-specific metrics
func (pe *PrometheusExporter) RecordBusinessMetric(metric *pb.MetricRequest) {
	switch metric.Type {
	case "pr_review_time":
		pe.prReviewTime.WithLabelValues(
			metric.Labels["repo"],
			metric.Labels["author"],
			metric.Team,
		).Set(metric.Value)

	case "pr_merge_time":
		pe.prMergeTime.WithLabelValues(
			metric.Labels["repo"],
			metric.Labels["author"],
			metric.Team,
		).Set(metric.Value)

	case "build_duration":
		pe.buildDuration.WithLabelValues(
			metric.Labels["project"],
			metric.Labels["branch"],
			metric.Labels["status"],
			metric.Source,
		).Set(metric.Value)

	case "build_success_rate":
		pe.buildSuccessRate.WithLabelValues(
			metric.Labels["project"],
			metric.Labels["branch"],
			metric.Source,
		).Set(metric.Value)

	case "deployment_frequency":
		pe.deploymentFrequency.WithLabelValues(
			metric.Labels["environment"],
			metric.Labels["service"],
			metric.Team,
		).Add(metric.Value)

	case "issue_resolution_time":
		pe.issueResolutionTime.WithLabelValues(
			metric.Labels["repo"],
			metric.Labels["assignee"],
			metric.Labels["priority"],
		).Set(metric.Value)

	case "commit_frequency":
		pe.commitFrequency.WithLabelValues(
			metric.Labels["repo"],
			metric.Labels["author"],
			metric.Labels["date"],
		).Add(metric.Value)

	default:
		pe.logger.WithField("type", metric.Type).Warn("Unknown metric type for Prometheus export")
	}
}

// EnhancedServer wraps the original metrics server with Prometheus integration
type EnhancedServer struct {
	*Server
	prometheus *PrometheusExporter
}

// NewEnhancedServer creates a metrics server with Prometheus integration
func NewEnhancedServer(server *Server, prometheus *PrometheusExporter) *EnhancedServer {
	return &EnhancedServer{
		Server:     server,
		prometheus: prometheus,
	}
}

// RecordMetric wraps the original RecordMetric with Prometheus export
func (es *EnhancedServer) RecordMetric(ctx context.Context, req *pb.MetricRequest) (*pb.MetricResponse, error) {
	start := time.Now()

	// Call original method
	resp, err := es.Server.RecordMetric(ctx, req)

	// Record system metrics
	duration := time.Since(start)
	status := "success"
	if err != nil {
		status = "error"
	}

	es.prometheus.RecordGRPCRequest("RecordMetric", status, duration)

	if resp.Success {
		es.prometheus.RecordMetricRecorded(req.Type, req.Source, req.Team)
		es.prometheus.RecordBusinessMetric(req)
	} else {
		es.prometheus.RecordStorageError("record_metric", "validation_error")
	}

	return resp, err
}

// RecordBatch wraps the original RecordBatch with Prometheus export
func (es *EnhancedServer) RecordBatch(ctx context.Context, req *pb.BatchMetricRequest) (*pb.MetricResponse, error) {
	start := time.Now()

	// Call original method
	resp, err := es.Server.RecordBatch(ctx, req)

	// Record system metrics
	duration := time.Since(start)
	status := "success"
	if err != nil {
		status = "error"
	}

	es.prometheus.RecordGRPCRequest("RecordBatch", status, duration)

	if resp.Success {
		for _, metric := range req.Metrics {
			es.prometheus.RecordMetricRecorded(metric.Type, metric.Source, metric.Team)
			es.prometheus.RecordBusinessMetric(metric)
		}
	} else {
		es.prometheus.RecordStorageError("record_batch", "batch_error")
	}

	return resp, err
}

// GetMetrics wraps the original GetMetrics with Prometheus export
func (es *EnhancedServer) GetMetrics(ctx context.Context, req *pb.GetMetricsRequest) (*pb.GetMetricsResponse, error) {
	start := time.Now()

	// Call original method
	resp, err := es.Server.GetMetrics(ctx, req)

	// Record system metrics
	duration := time.Since(start)
	status := "success"
	if err != nil {
		status = "error"
	}

	es.prometheus.RecordGRPCRequest("GetMetrics", status, duration)
	es.prometheus.RecordMetricQuery(status)

	return resp, err
}

// GetMetricTypes wraps the original GetMetricTypes with Prometheus export
func (es *EnhancedServer) GetMetricTypes(ctx context.Context, req *pb.GetMetricTypesRequest) (*pb.GetMetricTypesResponse, error) {
	start := time.Now()

	// Call original method
	resp, err := es.Server.GetMetricTypes(ctx, req)

	// Record system metrics
	duration := time.Since(start)
	status := "success"
	if err != nil {
		status = "error"
	}

	es.prometheus.RecordGRPCRequest("GetMetricTypes", status, duration)

	return resp, err
}

// Health wraps the original Health with Prometheus export
func (es *EnhancedServer) Health(ctx context.Context, req *pb.HealthRequest) (*pb.HealthResponse, error) {
	start := time.Now()

	// Call original method
	resp, err := es.Server.Health(ctx, req)

	// Record system metrics
	duration := time.Since(start)
	status := "success"
	if err != nil {
		status = "error"
	}

	es.prometheus.RecordGRPCRequest("Health", status, duration)

	return resp, err
}

// PrometheusBridge creates Prometheus metrics from stored metrics
type PrometheusBridge struct {
	prometheus *PrometheusExporter
	store      Storage
	logger     *logrus.Logger
}

// Storage interface for querying metrics
type Storage interface {
	GetMetrics(ctx context.Context, req *pb.GetMetricsRequest) ([]*pb.Metric, error)
}

// NewPrometheusBridge creates a new Prometheus bridge
func NewPrometheusBridge(prometheus *PrometheusExporter, store Storage, logger *logrus.Logger) *PrometheusBridge {
	return &PrometheusBridge{
		prometheus: prometheus,
		store:      store,
		logger:     logger,
	}
}

// SyncMetrics syncs stored metrics to Prometheus (useful for startup)
func (pb *PrometheusBridge) SyncMetrics(ctx context.Context) error {
	pb.logger.Info("Syncing stored metrics to Prometheus")

	// Get recent metrics (last 24 hours)
	req := &pb.GetMetricsRequest{
		StartTime: time.Now().Add(-24 * time.Hour),
		Limit:     10000,
	}

	metrics, err := pb.store.GetMetrics(ctx, req)
	if err != nil {
		return err
	}

	for _, metric := range metrics {
		metricRequest := &pb.MetricRequest{
			Type:      metric.Type,
			Value:     metric.Value,
			Labels:    metric.Labels,
			Timestamp: metric.Timestamp,
			Source:    metric.Source,
			Team:      metric.Team,
			Project:   metric.Project,
		}

		pb.prometheus.RecordBusinessMetric(metricRequest)
	}

	pb.logger.WithField("count", len(metrics)).Info("Synced metrics to Prometheus")
	return nil
}
