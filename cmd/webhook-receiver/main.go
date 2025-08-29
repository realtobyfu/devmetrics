package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"devmetrics/collectors/cicd"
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

	logger.Info("Starting CI/CD webhook receiver")

	// Get configuration from environment
	port := getEnv("PORT", "8090")
	metricsAddr := getEnv("METRICS_AGGREGATOR_ADDR", "localhost:50051")

	// Connect to metrics aggregator
	conn, err := grpc.Dial(metricsAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		logger.WithError(err).Fatal("Failed to connect to metrics aggregator")
	}
	defer conn.Close()

	metricsClient := pb.NewMetricsServiceClient(conn)

	// Test connection
	ctx := context.Background()
	if _, err := metricsClient.Health(ctx, &pb.HealthRequest{}); err != nil {
		logger.WithError(err).Fatal("Metrics aggregator health check failed")
	}

	logger.Info("Connected to metrics aggregator successfully")

	// Create webhook server
	webhookServer := cicd.NewWebhookServer(metricsClient, logger, port)

	// Setup context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	// Start webhook server in a goroutine
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- webhookServer.Start(ctx)
	}()

	// Wait for shutdown signal or error
	select {
	case sig := <-signals:
		logger.WithField("signal", sig.String()).Info("Shutdown signal received")
		cancel()
	case err := <-serverErr:
		if err != context.Canceled {
			logger.WithError(err).Error("Webhook server stopped with error")
		}
	}

	logger.Info("Webhook receiver stopped")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
