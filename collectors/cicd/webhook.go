package cicd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	pb "devmetrics/proto"

	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

// WebhookServer handles CI/CD webhook events
type WebhookServer struct {
	metricsClient pb.MetricsServiceClient
	logger        *logrus.Logger
	server        *http.Server
}

// NewWebhookServer creates a new webhook server
func NewWebhookServer(metricsClient pb.MetricsServiceClient, logger *logrus.Logger, port string) *WebhookServer {
	ws := &WebhookServer{
		metricsClient: metricsClient,
		logger:        logger,
	}

	router := mux.NewRouter()
	ws.setupRoutes(router)

	ws.server = &http.Server{
		Addr:    ":" + port,
		Handler: router,
	}

	return ws
}

func (ws *WebhookServer) setupRoutes(router *mux.Router) {
	// Jenkins webhooks
	router.HandleFunc("/webhooks/jenkins", ws.handleJenkinsWebhook).Methods("POST")

	// CircleCI webhooks
	router.HandleFunc("/webhooks/circleci", ws.handleCircleCIWebhook).Methods("POST")

	// GitHub Actions webhooks
	router.HandleFunc("/webhooks/github-actions", ws.handleGitHubActionsWebhook).Methods("POST")

	// Generic CI/CD webhook
	router.HandleFunc("/webhooks/generic", ws.handleGenericWebhook).Methods("POST")

	// Health check
	router.HandleFunc("/health", ws.handleHealth).Methods("GET")
}

// Start starts the webhook server
func (ws *WebhookServer) Start(ctx context.Context) error {
	ws.logger.WithField("addr", ws.server.Addr).Info("Starting CI/CD webhook server")

	errChan := make(chan error, 1)
	go func() {
		if err := ws.server.ListenAndServe(); err != http.ErrServerClosed {
			errChan <- err
		}
	}()

	select {
	case err := <-errChan:
		return err
	case <-ctx.Done():
		return ws.server.Shutdown(context.Background())
	}
}

// Jenkins webhook payload structures
type JenkinsWebhook struct {
	Name  string       `json:"name"`
	Url   string       `json:"url"`
	Build JenkinsBuild `json:"build"`
}

type JenkinsBuild struct {
	FullDisplayName string                 `json:"full_display_name"`
	Number          int                    `json:"number"`
	Phase           string                 `json:"phase"`  // STARTED, COMPLETED, FINALIZED
	Status          string                 `json:"status"` // SUCCESS, FAILURE, UNSTABLE, ABORTED
	Url             string                 `json:"url"`
	Timestamp       int64                  `json:"timestamp"`
	Duration        int64                  `json:"duration"`
	Parameters      map[string]interface{} `json:"parameters"`
}

func (ws *WebhookServer) handleJenkinsWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		ws.logger.WithError(err).Error("Failed to read Jenkins webhook body")
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	var webhook JenkinsWebhook
	if err := json.Unmarshal(body, &webhook); err != nil {
		ws.logger.WithError(err).Error("Failed to parse Jenkins webhook")
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	ws.logger.WithFields(logrus.Fields{
		"job":    webhook.Name,
		"build":  webhook.Build.Number,
		"phase":  webhook.Build.Phase,
		"status": webhook.Build.Status,
	}).Info("Received Jenkins webhook")

	// Process Jenkins build metrics
	if err := ws.processJenkinsBuild(r.Context(), &webhook); err != nil {
		ws.logger.WithError(err).Error("Failed to process Jenkins build")
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "OK")
}

func (ws *WebhookServer) processJenkinsBuild(ctx context.Context, webhook *JenkinsWebhook) error {
	// Only process completed builds
	if webhook.Build.Phase != "COMPLETED" {
		return nil
	}

	var metrics []*pb.MetricRequest
	timestamp := time.Unix(webhook.Build.Timestamp/1000, 0) // Jenkins timestamp is in milliseconds

	// Build duration metric
	if webhook.Build.Duration > 0 {
		metrics = append(metrics, &pb.MetricRequest{
			Type:      "build_duration",
			Value:     float64(webhook.Build.Duration) / 1000.0, // Convert to seconds
			Timestamp: timestamp,
			Source:    "jenkins",
			Labels: map[string]string{
				"job":    webhook.Name,
				"build":  fmt.Sprintf("%d", webhook.Build.Number),
				"status": webhook.Build.Status,
				"branch": ws.extractBranch(webhook.Build.Parameters),
			},
		})
	}

	// Build status metric (1 for success, 0 for failure)
	var statusValue float64 = 0
	if webhook.Build.Status == "SUCCESS" {
		statusValue = 1
	}

	metrics = append(metrics, &pb.MetricRequest{
		Type:      "build_success_rate",
		Value:     statusValue,
		Timestamp: timestamp,
		Source:    "jenkins",
		Labels: map[string]string{
			"job":    webhook.Name,
			"build":  fmt.Sprintf("%d", webhook.Build.Number),
			"status": webhook.Build.Status,
			"branch": ws.extractBranch(webhook.Build.Parameters),
		},
	})

	// Send metrics
	if len(metrics) > 0 {
		_, err := ws.metricsClient.RecordBatch(ctx, &pb.BatchMetricRequest{
			Metrics: metrics,
			BatchId: fmt.Sprintf("jenkins-%s-%d-%d", webhook.Name, webhook.Build.Number, time.Now().Unix()),
		})
		return err
	}

	return nil
}

// CircleCI webhook payload structures
type CircleCIWebhook struct {
	Type       string           `json:"type"`
	Id         string           `json:"id"`
	HappenedAt time.Time        `json:"happened_at"`
	Project    CircleCIProject  `json:"project"`
	Pipeline   CircleCIPipeline `json:"pipeline"`
	Workflow   CircleCIWorkflow `json:"workflow"`
	Job        CircleCIJob      `json:"job"`
}

type CircleCIProject struct {
	Id   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type CircleCIPipeline struct {
	Id        string    `json:"id"`
	Number    int       `json:"number"`
	CreatedAt time.Time `json:"created_at"`
}

type CircleCIWorkflow struct {
	Id        string    `json:"id"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	StoppedAt time.Time `json:"stopped_at"`
}

type CircleCIJob struct {
	Id        string    `json:"id"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	StartedAt time.Time `json:"started_at"`
	StoppedAt time.Time `json:"stopped_at"`
}

func (ws *WebhookServer) handleCircleCIWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		ws.logger.WithError(err).Error("Failed to read CircleCI webhook body")
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	var webhook CircleCIWebhook
	if err := json.Unmarshal(body, &webhook); err != nil {
		ws.logger.WithError(err).Error("Failed to parse CircleCI webhook")
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	ws.logger.WithFields(logrus.Fields{
		"type":     webhook.Type,
		"project":  webhook.Project.Name,
		"workflow": webhook.Workflow.Name,
		"job":      webhook.Job.Name,
		"status":   webhook.Job.Status,
	}).Info("Received CircleCI webhook")

	// Process CircleCI job metrics
	if err := ws.processCircleCIJob(r.Context(), &webhook); err != nil {
		ws.logger.WithError(err).Error("Failed to process CircleCI job")
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "OK")
}

func (ws *WebhookServer) processCircleCIJob(ctx context.Context, webhook *CircleCIWebhook) error {
	// Only process completed jobs
	if webhook.Job.Status != "success" && webhook.Job.Status != "failed" && webhook.Job.Status != "canceled" {
		return nil
	}

	var metrics []*pb.MetricRequest

	// Job duration metric
	if !webhook.Job.StartedAt.IsZero() && !webhook.Job.StoppedAt.IsZero() {
		duration := webhook.Job.StoppedAt.Sub(webhook.Job.StartedAt)

		metrics = append(metrics, &pb.MetricRequest{
			Type:      "build_duration",
			Value:     duration.Seconds(),
			Timestamp: webhook.Job.StoppedAt,
			Source:    "circleci",
			Labels: map[string]string{
				"project":  webhook.Project.Name,
				"workflow": webhook.Workflow.Name,
				"job":      webhook.Job.Name,
				"status":   webhook.Job.Status,
			},
		})
	}

	// Job success rate metric
	var statusValue float64 = 0
	if webhook.Job.Status == "success" {
		statusValue = 1
	}

	metrics = append(metrics, &pb.MetricRequest{
		Type:      "build_success_rate",
		Value:     statusValue,
		Timestamp: webhook.Job.StoppedAt,
		Source:    "circleci",
		Labels: map[string]string{
			"project":  webhook.Project.Name,
			"workflow": webhook.Workflow.Name,
			"job":      webhook.Job.Name,
			"status":   webhook.Job.Status,
		},
	})

	// Send metrics
	if len(metrics) > 0 {
		_, err := ws.metricsClient.RecordBatch(ctx, &pb.BatchMetricRequest{
			Metrics: metrics,
			BatchId: fmt.Sprintf("circleci-%s-%s-%d", webhook.Project.Id, webhook.Job.Id, time.Now().Unix()),
		})
		return err
	}

	return nil
}

// GitHub Actions webhook payload structure
type GitHubActionsWebhook struct {
	Action      string            `json:"action"`
	WorkflowRun GitHubWorkflowRun `json:"workflow_run"`
	Repository  GitHubRepository  `json:"repository"`
}

type GitHubWorkflowRun struct {
	Id           int64     `json:"id"`
	Name         string    `json:"name"`
	Status       string    `json:"status"`
	Conclusion   string    `json:"conclusion"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	RunStartedAt time.Time `json:"run_started_at"`
}

type GitHubRepository struct {
	Id       int64  `json:"id"`
	Name     string `json:"name"`
	FullName string `json:"full_name"`
}

func (ws *WebhookServer) handleGitHubActionsWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		ws.logger.WithError(err).Error("Failed to read GitHub Actions webhook body")
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	var webhook GitHubActionsWebhook
	if err := json.Unmarshal(body, &webhook); err != nil {
		ws.logger.WithError(err).Error("Failed to parse GitHub Actions webhook")
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	ws.logger.WithFields(logrus.Fields{
		"action":     webhook.Action,
		"repository": webhook.Repository.FullName,
		"workflow":   webhook.WorkflowRun.Name,
		"status":     webhook.WorkflowRun.Status,
		"conclusion": webhook.WorkflowRun.Conclusion,
	}).Info("Received GitHub Actions webhook")

	// Process GitHub Actions workflow metrics
	if err := ws.processGitHubActions(r.Context(), &webhook); err != nil {
		ws.logger.WithError(err).Error("Failed to process GitHub Actions workflow")
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "OK")
}

func (ws *WebhookServer) processGitHubActions(ctx context.Context, webhook *GitHubActionsWebhook) error {
	// Only process completed workflows
	if webhook.Action != "completed" || webhook.WorkflowRun.Status != "completed" {
		return nil
	}

	var metrics []*pb.MetricRequest

	// Workflow duration metric
	if !webhook.WorkflowRun.RunStartedAt.IsZero() && !webhook.WorkflowRun.UpdatedAt.IsZero() {
		duration := webhook.WorkflowRun.UpdatedAt.Sub(webhook.WorkflowRun.RunStartedAt)

		metrics = append(metrics, &pb.MetricRequest{
			Type:      "build_duration",
			Value:     duration.Seconds(),
			Timestamp: webhook.WorkflowRun.UpdatedAt,
			Source:    "github-actions",
			Labels: map[string]string{
				"repository": webhook.Repository.FullName,
				"workflow":   webhook.WorkflowRun.Name,
				"conclusion": webhook.WorkflowRun.Conclusion,
			},
		})
	}

	// Workflow success rate metric
	var statusValue float64 = 0
	if webhook.WorkflowRun.Conclusion == "success" {
		statusValue = 1
	}

	metrics = append(metrics, &pb.MetricRequest{
		Type:      "build_success_rate",
		Value:     statusValue,
		Timestamp: webhook.WorkflowRun.UpdatedAt,
		Source:    "github-actions",
		Labels: map[string]string{
			"repository": webhook.Repository.FullName,
			"workflow":   webhook.WorkflowRun.Name,
			"conclusion": webhook.WorkflowRun.Conclusion,
		},
	})

	// Send metrics
	if len(metrics) > 0 {
		_, err := ws.metricsClient.RecordBatch(ctx, &pb.BatchMetricRequest{
			Metrics: metrics,
			BatchId: fmt.Sprintf("github-actions-%d-%d", webhook.Repository.Id, webhook.WorkflowRun.Id),
		})
		return err
	}

	return nil
}

// Generic webhook for custom CI/CD systems
type GenericWebhook struct {
	Type      string            `json:"type"`
	Value     float64           `json:"value"`
	Timestamp time.Time         `json:"timestamp"`
	Labels    map[string]string `json:"labels"`
	Source    string            `json:"source"`
}

func (ws *WebhookServer) handleGenericWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		ws.logger.WithError(err).Error("Failed to read generic webhook body")
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	var webhook GenericWebhook
	if err := json.Unmarshal(body, &webhook); err != nil {
		ws.logger.WithError(err).Error("Failed to parse generic webhook")
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	ws.logger.WithFields(logrus.Fields{
		"type":   webhook.Type,
		"value":  webhook.Value,
		"source": webhook.Source,
	}).Info("Received generic webhook")

	// Set default timestamp if not provided
	if webhook.Timestamp.IsZero() {
		webhook.Timestamp = time.Now()
	}

	// Record the metric
	_, err = ws.metricsClient.RecordMetric(r.Context(), &pb.MetricRequest{
		Type:      webhook.Type,
		Value:     webhook.Value,
		Timestamp: webhook.Timestamp,
		Source:    webhook.Source,
		Labels:    webhook.Labels,
	})

	if err != nil {
		ws.logger.WithError(err).Error("Failed to record generic metric")
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "OK")
}

func (ws *WebhookServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "OK")
}

// Helper functions
func (ws *WebhookServer) extractBranch(parameters map[string]interface{}) string {
	// Try common parameter names for branch
	if branch, ok := parameters["BRANCH_NAME"]; ok {
		if branchStr, ok := branch.(string); ok {
			return branchStr
		}
	}

	if branch, ok := parameters["GIT_BRANCH"]; ok {
		if branchStr, ok := branch.(string); ok {
			return branchStr
		}
	}

	return "unknown"
}
