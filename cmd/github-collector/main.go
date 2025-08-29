package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"devmetrics/collectors/github"
	pb "devmetrics/proto"

	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	// Initialize logger
	logger := logrus.New()
	logger.SetFormatter(&logrus.JSONFormatter{})
	logger.SetLevel(logrus.InfoLevel)

	logger.Info("Starting GitHub collector")

	// Get configuration from environment
	config := &github.Config{
		Token:         getEnv("GITHUB_TOKEN", ""),
		Organizations: parseStringList(getEnv("GITHUB_ORGS", "")),
		Repositories:  parseStringList(getEnv("GITHUB_REPOS", "")),
		PollInterval:  parseDuration(getEnv("POLL_INTERVAL", "15m")),
		MaxConcurrent: 5,
	}

	// Validate configuration
	if config.Token == "" {
		logger.Fatal("GITHUB_TOKEN environment variable is required")
	}

	if len(config.Repositories) == 0 {
		logger.Fatal("GITHUB_REPOS environment variable is required")
	}

	// Connect to metrics aggregator
	metricsAddr := getEnv("METRICS_AGGREGATOR_ADDR", "localhost:50051")
	conn, err := grpc.Dial(metricsAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logger.WithError(err).Fatal("Failed to connect to metrics aggregator")
	}
	defer conn.Close()

	metricsClient := pb.NewMetricsServiceClient(conn)

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := metricsClient.Health(ctx, &pb.HealthRequest{}); err != nil {
		logger.WithError(err).Fatal("Metrics aggregator health check failed")
	}

	logger.Info("Connected to metrics aggregator successfully")

	// Create GitHub collector
	collector, err := github.NewCollector(config, metricsClient, logger)
	if err != nil {
		logger.WithError(err).Fatal("Failed to create GitHub collector")
	}

	// Setup context for graceful shutdown
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	// Start collector in a goroutine
	collectorErr := make(chan error, 1)
	go func() {
		collectorErr <- collector.Start(ctx)
	}()

	// Wait for shutdown signal or error
	select {
	case sig := <-signals:
		logger.WithField("signal", sig.String()).Info("Shutdown signal received")
		cancel()
	case err := <-collectorErr:
		if err != context.Canceled {
			logger.WithError(err).Error("Collector stopped with error")
		}
	}

	logger.Info("GitHub collector stopped")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func parseStringList(value string) []string {
	if value == "" {
		return []string{}
	}

	var result []string
	for _, item := range strings.Split(value, ",") {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func parseDuration(value string) time.Duration {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return 15 * time.Minute // Default fallback
	}
	return duration
}
