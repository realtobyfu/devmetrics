package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"devmetrics/pkg/metrics"
	"devmetrics/pkg/storage"
	pb "devmetrics/proto"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

const (
	defaultGRPCPort = "50051"
	defaultHTTPPort = "8080"
)

func main() {
	// Initialize logger
	logger := logrus.New()
	logger.SetFormatter(&logrus.JSONFormatter{})
	logger.SetLevel(logrus.InfoLevel)

	// Get configuration from environment
	grpcPort := getEnv("GRPC_PORT", defaultGRPCPort)
	httpPort := getEnv("HTTP_PORT", defaultHTTPPort)

	logger.WithFields(logrus.Fields{
		"grpc_port": grpcPort,
		"http_port": httpPort,
	}).Info("Starting DevMetrics Aggregator")

	// Initialize storage
	// For production, this would be configurable (Redis, PostgreSQL, etc.)
	store := storage.NewMemoryStore()
	defer store.Close()

	// Initialize metrics server
	metricsServer := metrics.NewServer(store, logger)

	// Setup gRPC server
	grpcServer := setupGRPCServer(metricsServer, logger)

	// Setup HTTP server for Prometheus metrics and health checks
	httpServer := setupHTTPServer(httpPort, metricsServer, logger)

	// Start servers
	errChan := make(chan error, 2)

	// Start gRPC server
	go func() {
		if err := startGRPCServer(grpcServer, grpcPort, logger); err != nil {
			errChan <- fmt.Errorf("gRPC server error: %w", err)
		}
	}()

	// Start HTTP server
	go func() {
		logger.WithField("port", httpPort).Info("Starting HTTP server")
		if err := httpServer.ListenAndServe(); err != http.ErrServerClosed {
			errChan <- fmt.Errorf("HTTP server error: %w", err)
		}
	}()

	// Wait for shutdown signal
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errChan:
		logger.WithError(err).Fatal("Server startup failed")
	case sig := <-shutdown:
		logger.WithField("signal", sig.String()).Info("Shutdown signal received")
	}

	// Graceful shutdown
	logger.Info("Shutting down servers...")

	// Shutdown HTTP server
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		logger.WithError(err).Error("HTTP server shutdown error")
	}

	// Shutdown gRPC server
	grpcServer.GracefulStop()

	logger.Info("Servers shut down successfully")
}

func setupGRPCServer(metricsServer *metrics.Server, logger *logrus.Logger) *grpc.Server {
	// Setup gRPC server with middleware
	server := grpc.NewServer(
		grpc.UnaryInterceptor(loggingInterceptor(logger)),
	)

	// Register services
	pb.RegisterMetricsServiceServer(server, metricsServer)

	// Enable reflection for development
	reflection.Register(server)

	return server
}

func setupHTTPServer(port string, metricsServer *metrics.Server, logger *logrus.Logger) *http.Server {
	mux := http.NewServeMux()

	// Prometheus metrics endpoint
	mux.Handle("/metrics", promhttp.Handler())

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		resp, err := metricsServer.Health(ctx, &pb.HealthRequest{})
		if err != nil || !resp.Healthy {
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintf(w, "Unhealthy: %s", resp.Status)
			return
		}

		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "OK")
	})

	// Ready check endpoint
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "Ready")
	})

	return &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}
}

func startGRPCServer(server *grpc.Server, port string, logger *logrus.Logger) error {
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return fmt.Errorf("failed to listen on port %s: %w", port, err)
	}

	logger.WithField("port", port).Info("Starting gRPC server")
	return server.Serve(lis)
}

func loggingInterceptor(logger *logrus.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		start := time.Now()

		resp, err := handler(ctx, req)

		duration := time.Since(start)

		fields := logrus.Fields{
			"method":   info.FullMethod,
			"duration": duration,
		}

		if err != nil {
			fields["error"] = err.Error()
			logger.WithFields(fields).Error("gRPC call failed")
		} else {
			logger.WithFields(fields).Info("gRPC call completed")
		}

		return resp, err
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
