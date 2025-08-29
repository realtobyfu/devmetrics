package storage

import (
	"context"
	"fmt"
	"sync"
	"time"

	pb "devmetrics/proto"
	"github.com/google/uuid"
)

// MemoryStore implements MetricsStore using in-memory storage
// This is useful for development and testing
type MemoryStore struct {
	mu          sync.RWMutex
	metrics     []*pb.Metric
	metricTypes map[string]*pb.MetricType
}

// NewMemoryStore creates a new in-memory metrics store
func NewMemoryStore() *MemoryStore {
	store := &MemoryStore{
		metrics:     make([]*pb.Metric, 0),
		metricTypes: make(map[string]*pb.MetricType),
	}

	// Initialize with common metric types
	store.initializeMetricTypes()
	return store
}

func (ms *MemoryStore) initializeMetricTypes() {
	commonTypes := []*pb.MetricType{
		{
			Name:         "pr_review_time",
			Description:  "Time from PR creation to first review",
			Unit:         "seconds",
			CommonLabels: []string{"repo", "author", "team"},
		},
		{
			Name:         "pr_merge_time",
			Description:  "Time from PR creation to merge",
			Unit:         "seconds",
			CommonLabels: []string{"repo", "author", "team"},
		},
		{
			Name:         "build_duration",
			Description:  "Time to complete CI/CD build",
			Unit:         "seconds",
			CommonLabels: []string{"project", "branch", "status"},
		},
		{
			Name:         "test_duration",
			Description:  "Time to run test suite",
			Unit:         "seconds",
			CommonLabels: []string{"project", "test_type", "status"},
		},
		{
			Name:         "deployment_frequency",
			Description:  "Number of deployments per time period",
			Unit:         "count",
			CommonLabels: []string{"environment", "service", "team"},
		},
		{
			Name:         "issue_resolution_time",
			Description:  "Time to resolve issues",
			Unit:         "seconds",
			CommonLabels: []string{"repo", "priority", "assignee"},
		},
	}

	for _, metricType := range commonTypes {
		ms.metricTypes[metricType.Name] = metricType
	}
}

// RecordMetric stores a single metric
func (ms *MemoryStore) RecordMetric(ctx context.Context, metric *pb.MetricRequest) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	// Convert MetricRequest to Metric with generated ID
	storedMetric := &pb.Metric{
		Id:        uuid.New().String(),
		Type:      metric.Type,
		Value:     metric.Value,
		Labels:    metric.Labels,
		Timestamp: metric.Timestamp,
		Source:    metric.Source,
		Team:      metric.Team,
		Project:   metric.Project,
	}

	ms.metrics = append(ms.metrics, storedMetric)

	// Register new metric type if not exists
	if _, exists := ms.metricTypes[metric.Type]; !exists {
		ms.metricTypes[metric.Type] = &pb.MetricType{
			Name:        metric.Type,
			Description: fmt.Sprintf("Custom metric: %s", metric.Type),
			Unit:        "unknown",
		}
	}

	return nil
}

// RecordBatch stores multiple metrics
func (ms *MemoryStore) RecordBatch(ctx context.Context, metrics []*pb.MetricRequest) error {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	for _, metric := range metrics {
		storedMetric := &pb.Metric{
			Id:        uuid.New().String(),
			Type:      metric.Type,
			Value:     metric.Value,
			Labels:    metric.Labels,
			Timestamp: metric.Timestamp,
			Source:    metric.Source,
			Team:      metric.Team,
			Project:   metric.Project,
		}

		ms.metrics = append(ms.metrics, storedMetric)

		// Register new metric type if not exists
		if _, exists := ms.metricTypes[metric.Type]; !exists {
			ms.metricTypes[metric.Type] = &pb.MetricType{
				Name:        metric.Type,
				Description: fmt.Sprintf("Custom metric: %s", metric.Type),
				Unit:        "unknown",
			}
		}
	}

	return nil
}

// GetMetrics retrieves metrics based on query parameters
func (ms *MemoryStore) GetMetrics(ctx context.Context, req *pb.GetMetricsRequest) ([]*pb.Metric, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	var result []*pb.Metric

	for _, metric := range ms.metrics {
		if ms.matchesFilter(metric, req) {
			result = append(result, metric)
		}
	}

	// Apply limit
	if req.Limit > 0 && int32(len(result)) > req.Limit {
		result = result[:req.Limit]
	}

	return result, nil
}

// matchesFilter checks if a metric matches the query filter
func (ms *MemoryStore) matchesFilter(metric *pb.Metric, req *pb.GetMetricsRequest) bool {
	// Filter by metric types
	if len(req.MetricTypes) > 0 {
		found := false
		for _, metricType := range req.MetricTypes {
			if metric.Type == metricType {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	// Filter by labels
	for labelKey, labelValue := range req.Labels {
		if metricValue, exists := metric.Labels[labelKey]; !exists || metricValue != labelValue {
			return false
		}
	}

	// Filter by time range
	if !req.StartTime.IsZero() && metric.Timestamp.Before(req.StartTime) {
		return false
	}

	if !req.EndTime.IsZero() && metric.Timestamp.After(req.EndTime) {
		return false
	}

	return true
}

// GetMetricTypes returns available metric types
func (ms *MemoryStore) GetMetricTypes(ctx context.Context) ([]*pb.MetricType, error) {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	var types []*pb.MetricType
	for _, metricType := range ms.metricTypes {
		types = append(types, metricType)
	}

	return types, nil
}

// Health checks the storage backend health
func (ms *MemoryStore) Health(ctx context.Context) error {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	// Memory store is always healthy if accessible
	return nil
}

// Close closes the storage connection
func (ms *MemoryStore) Close() error {
	ms.mu.Lock()
	defer ms.mu.Unlock()

	// Clear all data
	ms.metrics = nil
	ms.metricTypes = nil

	return nil
}

// GetMetricsCount returns the total number of stored metrics
func (ms *MemoryStore) GetMetricsCount() int {
	ms.mu.RLock()
	defer ms.mu.RUnlock()

	return len(ms.metrics)
}
