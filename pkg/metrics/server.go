package metrics

import (
	"context"
	"fmt"
	"time"

	"devmetrics/pkg/storage"
	pb "devmetrics/proto"

	"github.com/sirupsen/logrus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Server implements the MetricsService gRPC server
type Server struct {
	pb.UnimplementedMetricsServiceServer
	store  storage.MetricsStore
	logger *logrus.Logger
}

// NewServer creates a new metrics server
func NewServer(store storage.MetricsStore, logger *logrus.Logger) *Server {
	return &Server{
		store:  store,
		logger: logger,
	}
}

// RecordMetric records a single metric
func (s *Server) RecordMetric(ctx context.Context, req *pb.MetricRequest) (*pb.MetricResponse, error) {
	s.logger.WithFields(logrus.Fields{
		"type":   req.Type,
		"value":  req.Value,
		"source": req.Source,
		"team":   req.Team,
	}).Info("Recording metric")

	// Validate request
	if err := s.validateMetricRequest(req); err != nil {
		s.logger.WithError(err).Error("Invalid metric request")
		return &pb.MetricResponse{
			Success: false,
			Message: err.Error(),
		}, status.Error(codes.InvalidArgument, err.Error())
	}

	// Set timestamp if not provided
	if req.Timestamp.IsZero() {
		req.Timestamp = time.Now()
	}

	// Store the metric
	if err := s.store.RecordMetric(ctx, req); err != nil {
		s.logger.WithError(err).Error("Failed to store metric")
		return &pb.MetricResponse{
			Success: false,
			Message: "Failed to store metric",
			Errors:  []string{err.Error()},
		}, status.Error(codes.Internal, "Failed to store metric")
	}

	return &pb.MetricResponse{
		Success:         true,
		Message:         "Metric recorded successfully",
		MetricsRecorded: 1,
	}, nil
}

// RecordBatch records multiple metrics in a single call
func (s *Server) RecordBatch(ctx context.Context, req *pb.BatchMetricRequest) (*pb.MetricResponse, error) {
	s.logger.WithFields(logrus.Fields{
		"batch_id":     req.BatchId,
		"metric_count": len(req.Metrics),
	}).Info("Recording batch metrics")

	var errors []string
	var validMetrics []*pb.MetricRequest

	// Validate all metrics
	for i, metric := range req.Metrics {
		if err := s.validateMetricRequest(metric); err != nil {
			errors = append(errors, fmt.Sprintf("Metric %d: %s", i, err.Error()))
			continue
		}

		// Set timestamp if not provided
		if metric.Timestamp.IsZero() {
			metric.Timestamp = time.Now()
		}

		validMetrics = append(validMetrics, metric)
	}

	if len(validMetrics) == 0 {
		return &pb.MetricResponse{
			Success: false,
			Message: "No valid metrics to record",
			Errors:  errors,
		}, status.Error(codes.InvalidArgument, "No valid metrics to record")
	}

	// Store valid metrics
	if err := s.store.RecordBatch(ctx, validMetrics); err != nil {
		s.logger.WithError(err).Error("Failed to store batch metrics")
		return &pb.MetricResponse{
			Success: false,
			Message: "Failed to store metrics",
			Errors:  append(errors, err.Error()),
		}, status.Error(codes.Internal, "Failed to store metrics")
	}

	response := &pb.MetricResponse{
		Success:         true,
		Message:         fmt.Sprintf("Recorded %d metrics successfully", len(validMetrics)),
		MetricsRecorded: int32(len(validMetrics)),
	}

	if len(errors) > 0 {
		response.Errors = errors
	}

	return response, nil
}

// GetMetrics retrieves metrics based on query parameters
func (s *Server) GetMetrics(ctx context.Context, req *pb.GetMetricsRequest) (*pb.GetMetricsResponse, error) {
	s.logger.WithFields(logrus.Fields{
		"metric_types": req.MetricTypes,
		"labels":       req.Labels,
		"limit":        req.Limit,
	}).Info("Querying metrics")

	// Validate query parameters
	if req.Limit < 0 {
		return nil, status.Error(codes.InvalidArgument, "Limit cannot be negative")
	}

	if req.Limit == 0 {
		req.Limit = 100 // Default limit
	}

	if req.Limit > 10000 {
		req.Limit = 10000 // Maximum limit
	}

	// Query storage
	metrics, err := s.store.GetMetrics(ctx, req)
	if err != nil {
		s.logger.WithError(err).Error("Failed to query metrics")
		return nil, status.Error(codes.Internal, "Failed to query metrics")
	}

	return &pb.GetMetricsResponse{
		Metrics:    metrics,
		TotalCount: int32(len(metrics)),
	}, nil
}

// GetMetricTypes returns available metric types
func (s *Server) GetMetricTypes(ctx context.Context, req *pb.GetMetricTypesRequest) (*pb.GetMetricTypesResponse, error) {
	s.logger.Info("Querying metric types")

	metricTypes, err := s.store.GetMetricTypes(ctx)
	if err != nil {
		s.logger.WithError(err).Error("Failed to query metric types")
		return nil, status.Error(codes.Internal, "Failed to query metric types")
	}

	return &pb.GetMetricTypesResponse{
		MetricTypes: metricTypes,
	}, nil
}

// Health performs a health check
func (s *Server) Health(ctx context.Context, req *pb.HealthRequest) (*pb.HealthResponse, error) {
	details := make(map[string]string)
	healthy := true
	status := "OK"

	// Check storage health
	if err := s.store.Health(ctx); err != nil {
		healthy = false
		status = "Storage unhealthy"
		details["storage_error"] = err.Error()
		s.logger.WithError(err).Warn("Storage health check failed")
	}

	details["timestamp"] = time.Now().Format(time.RFC3339)
	details["service"] = "metrics-aggregator"

	if healthy {
		s.logger.Info("Health check passed")
	} else {
		s.logger.Warn("Health check failed")
	}

	return &pb.HealthResponse{
		Healthy: healthy,
		Status:  status,
		Details: details,
	}, nil
}

// validateMetricRequest validates a metric request
func (s *Server) validateMetricRequest(req *pb.MetricRequest) error {
	if req.Type == "" {
		return fmt.Errorf("metric type is required")
	}

	if req.Value < 0 && !isValidNegativeMetric(req.Type) {
		return fmt.Errorf("metric value cannot be negative for type %s", req.Type)
	}

	if req.Labels == nil {
		req.Labels = make(map[string]string)
	}

	return nil
}

// isValidNegativeMetric checks if a metric type allows negative values
func isValidNegativeMetric(metricType string) bool {
	// Some metrics can have negative values (e.g., performance deltas)
	negativeAllowedTypes := map[string]bool{
		"performance_delta": true,
		"memory_change":     true,
		"score_change":      true,
	}

	return negativeAllowedTypes[metricType]
}
