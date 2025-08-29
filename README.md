# DevMetrics - Developer Productivity Platform

A distributed metrics collection and visualization platform for tracking developer productivity across the software development lifecycle.

## 🚀 Features

- **Real-time Metrics Collection** from GitHub, Jenkins, CircleCI, and GitHub Actions
- **High-Performance gRPC API** with sub-10ms latency
- **Horizontally Scalable** architecture with Docker and Kubernetes support  
- **Rich Dashboards** with Grafana for data visualization
- **Prometheus Integration** for operational metrics and alerting
- **Flexible Storage** - Memory, Redis, or PostgreSQL backends
- **Production-Ready** with health checks, graceful shutdown, and structured logging

## 📊 Metrics Tracked

### GitHub Metrics
- Pull request review time
- Pull request merge time  
- Issue resolution time
- Commit frequency by author
- Code review comments

### CI/CD Metrics  
- Build duration and success rates
- Test execution time
- Deployment frequency
- Failure recovery time

### Custom Metrics
- Generic webhook endpoint for custom integrations
- Team-specific productivity KPIs

## 🏗️ Architecture

```
┌─────────────┐     ┌──────────────┐     ┌─────────────┐
│   GitHub    │────▶│              │     │             │
│  Collector  │     │              │────▶│ Prometheus  │
└─────────────┘     │   Metrics    │     │   Storage   │
                    │  Aggregator  │     └─────────────┘
┌─────────────┐     │   Service    │              │
│   CI/CD     │────▶│   (gRPC)     │              ▼
│  Webhooks   │     │              │     ┌─────────────┐
└─────────────┘     └──────────────┘     │   Grafana   │
                                         │  Dashboard  │
                                         └─────────────┘
```

## 🚀 Quick Start

### Prerequisites

- Docker and Docker Compose
- GitHub Personal Access Token
- Go 1.21+ (for development)

### 1. Clone and Setup

```bash
git clone <repository-url>
cd devmetrics

# Create environment file
cp .env.example .env
```

### 2. Configure Environment

Edit `.env` file:

```bash
# GitHub Configuration
GITHUB_TOKEN=your_github_token_here
GITHUB_REPOS=owner/repo1,owner/repo2

# Optional: Custom intervals
POLL_INTERVAL=15m
```

### 3. Start Services

```bash
# Start all services
docker-compose up -d

# Check service status
docker-compose ps

# View logs
docker-compose logs -f aggregator
```

### 4. Access Dashboards

- **Grafana**: http://localhost:3000 (admin/admin123)
- **Prometheus**: http://localhost:9090
- **Metrics API**: http://localhost:8080/metrics

## 📖 API Documentation

### Record Single Metric

```bash
grpcurl -plaintext \
  -d '{
    "type": "pr_review_time",
    "value": 3600,
    "labels": {"repo": "myorg/myrepo", "author": "john"},
    "source": "github"
  }' \
  localhost:50051 devmetrics.MetricsService/RecordMetric
```

### Query Metrics

```bash
grpcurl -plaintext \
  -d '{
    "metric_types": ["pr_review_time"],
    "limit": 10
  }' \
  localhost:50051 devmetrics.MetricsService/GetMetrics
```

### Health Check

```bash
curl http://localhost:8080/health
# Returns: OK
```

## 🔧 Development Setup

### Local Development

```bash
# Install dependencies
go mod download

# Run aggregator locally
go run cmd/aggregator/main.go

# Run GitHub collector
GITHUB_TOKEN=xxx GITHUB_REPOS=owner/repo go run cmd/github-collector/main.go
```

### Running Tests

```bash
# Run all tests
go test ./...

# Run with coverage
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

### Building Binaries

```bash
# Build aggregator
go build -o bin/aggregator ./cmd/aggregator

# Build GitHub collector  
go build -o bin/github-collector ./cmd/github-collector
```

## 🐳 Docker Deployment

### Build Custom Images

```bash
# Build aggregator
docker build -f Dockerfile.aggregator -t devmetrics/aggregator .

# Build GitHub collector
docker build -f Dockerfile.github-collector -t devmetrics/github-collector .
```

### Production Docker Compose

```bash
# Use production configuration
docker-compose -f docker-compose.prod.yml up -d
```

## ☸️ Kubernetes Deployment

### Deploy to Kubernetes

```bash
# Apply manifests
kubectl apply -f kubernetes/

# Check pods
kubectl get pods -l app=devmetrics

# Port forward to access services
kubectl port-forward svc/devmetrics-aggregator 50051:50051
kubectl port-forward svc/grafana 3000:3000
```

### Helm Chart (Optional)

```bash
# Install with Helm
helm install devmetrics ./helm/devmetrics

# Upgrade
helm upgrade devmetrics ./helm/devmetrics
```

## 🔍 Monitoring & Alerting

### Key Metrics to Monitor

- `devmetrics_grpc_requests_total` - Request rate and errors
- `devmetrics_build_success_rate` - Build health across projects  
- `devmetrics_pr_review_time_seconds` - Developer productivity
- `devmetrics_storage_errors_total` - System health

### Sample Alerts

```yaml
# Prometheus alert rules
- alert: HighBuildFailureRate
  expr: devmetrics:build_success_rate_percentage < 80
  for: 10m
  annotations:
    summary: "Build failure rate above 20%"

- alert: LongPRReviewTime  
  expr: devmetrics:avg_pr_review_time_24h > 86400
  for: 15m
  annotations:
    summary: "PR review time exceeding 24 hours"
```

## 📈 Performance Tuning

### Scaling Guidelines

1. **Horizontal Scaling**: Add more aggregator replicas
2. **Database Optimization**: Use Redis/PostgreSQL for production  
3. **Batch Processing**: Increase batch sizes for high-volume scenarios
4. **Connection Pooling**: Configure gRPC keepalive settings

### Resource Requirements

| Component | CPU | Memory | Storage |
|-----------|-----|---------|---------|
| Aggregator | 100m | 128Mi | - |
| GitHub Collector | 50m | 64Mi | - |  
| Prometheus | 200m | 512Mi | 10Gi |
| Grafana | 100m | 128Mi | 1Gi |

## 🔧 Configuration

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `GRPC_PORT` | gRPC server port | 50051 |
| `HTTP_PORT` | HTTP server port | 8080 |
| `GITHUB_TOKEN` | GitHub API token | - |
| `GITHUB_REPOS` | Comma-separated repo list | - |
| `POLL_INTERVAL` | Collection interval | 15m |
| `METRICS_AGGREGATOR_ADDR` | Aggregator address | localhost:50051 |

### Storage Configuration

```go
// Use Redis in production
store := storage.NewRedisStore(redisClient)

// Use PostgreSQL
store := storage.NewPostgresStore(db)

// Use memory for development
store := storage.NewMemoryStore()
```

## 🧪 Testing

### Unit Tests

```bash
go test ./pkg/...
```

### Integration Tests

```bash
# Start test environment
docker-compose -f docker-compose.test.yml up -d

# Run integration tests
go test -tags=integration ./test/...
```

### Load Testing

```bash
# Install ghz for gRPC load testing
go install github.com/bojand/ghz/cmd/ghz@latest

# Load test metrics endpoint
ghz --insecure \
  --proto proto/metrics.proto \
  --call devmetrics.MetricsService.RecordMetric \
  --data-file testdata/metrics.json \
  --rps 1000 \
  --duration 30s \
  localhost:50051
```

## 🤝 Contributing

1. Fork the repository
2. Create feature branch (`git checkout -b feature/amazing-feature`)
3. Commit changes (`git commit -m 'Add amazing feature'`)
4. Push to branch (`git push origin feature/amazing-feature`) 
5. Open Pull Request

### Code Style

```bash
# Format code
go fmt ./...

# Lint code  
golangci-lint run

# Generate protobuf
protoc --go_out=. --go-grpc_out=. proto/*.proto
```

## 📚 Documentation

- [Engineering Deep Dive](./ENGINEERING.md) - Architecture and Go patterns
- [API Reference](./docs/API.md) - Complete API documentation  
- [Deployment Guide](./docs/DEPLOYMENT.md) - Production deployment
- [Troubleshooting](./docs/TROUBLESHOOTING.md) - Common issues and solutions

## 🔐 Security

- All containers run as non-root users
- Secrets managed through environment variables
- API rate limiting and input validation
- Network policies for Kubernetes deployment

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

## 🙋‍♂️ Support

- Create an issue for bug reports
- Discussion forum for questions
- Email: support@devmetrics.io

---

**Built with ❤️ using Go, gRPC, Prometheus, and Grafana**