package storage

import (
	"context"
	"time"

	pb "devmetrics/proto"
)

// MetricsStore defines the interface for storing and retrieving metrics
type MetricsStore interface {
	// RecordMetric stores a single metric
	RecordMetric(ctx context.Context, metric *pb.MetricRequest) error

	// RecordBatch stores multiple metrics in a single operation
	RecordBatch(ctx context.Context, metrics []*pb.MetricRequest) error

	// GetMetrics retrieves metrics based on query parameters
	GetMetrics(ctx context.Context, req *pb.GetMetricsRequest) ([]*pb.Metric, error)

	// GetMetricTypes returns available metric types with metadata
	GetMetricTypes(ctx context.Context) ([]*pb.MetricType, error)

	// Health checks the storage backend health
	Health(ctx context.Context) error

	// Close closes the storage connection
	Close() error
}

// QueryFilter represents filtering options for metric queries
type QueryFilter struct {
	MetricTypes []string
	Labels      map[string]string
	StartTime   time.Time
	EndTime     time.Time
	Limit       int32
	Offset      int32
}

// AggregationQuery represents aggregation options
type AggregationQuery struct {
	Function string // avg, sum, count, max, min
	GroupBy  string // label key to group by
	Interval string // time interval for time-based grouping
}
