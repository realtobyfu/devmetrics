package github

import (
	"context"
	"fmt"
	"sync"
	"time"

	pb "devmetrics/proto"

	"github.com/google/go-github/v56/github"
	"github.com/sirupsen/logrus"
	"golang.org/x/oauth2"
	"google.golang.org/grpc"
)

// Collector handles GitHub API interactions and metric collection
type Collector struct {
	client        *github.Client
	metricsClient pb.MetricsServiceClient
	logger        *logrus.Logger
	rateLimiter   *RateLimiter
	config        *Config
}

// Config holds GitHub collector configuration
type Config struct {
	Token         string
	Organizations []string
	Repositories  []string
	PollInterval  time.Duration
	MaxConcurrent int
}

// RateLimiter handles GitHub API rate limiting
type RateLimiter struct {
	tokens chan struct{}
	mu     sync.Mutex
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter(requestsPerSecond int) *RateLimiter {
	rl := &RateLimiter{
		tokens: make(chan struct{}, requestsPerSecond),
	}

	// Fill the bucket initially
	for i := 0; i < requestsPerSecond; i++ {
		rl.tokens <- struct{}{}
	}

	// Refill tokens every second
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()

		for range ticker.C {
			select {
			case rl.tokens <- struct{}{}:
			default:
				// Bucket is full
			}
		}
	}()

	return rl
}

// Wait blocks until a token is available
func (rl *RateLimiter) Wait() {
	<-rl.tokens
}

// NewCollector creates a new GitHub collector
func NewCollector(config *Config, metricsClient pb.MetricsServiceClient, logger *logrus.Logger) (*Collector, error) {
	if config.Token == "" {
		return nil, fmt.Errorf("GitHub token is required")
	}

	// Setup OAuth2 client
	ts := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: config.Token},
	)
	tc := oauth2.NewClient(context.Background(), ts)

	client := github.NewClient(tc)

	// Default configuration
	if config.PollInterval == 0 {
		config.PollInterval = 15 * time.Minute
	}
	if config.MaxConcurrent == 0 {
		config.MaxConcurrent = 5
	}

	return &Collector{
		client:        client,
		metricsClient: metricsClient,
		logger:        logger,
		rateLimiter:   NewRateLimiter(5000), // GitHub allows 5000 requests per hour
		config:        config,
	}, nil
}

// Start begins the collection process
func (c *Collector) Start(ctx context.Context) error {
	c.logger.Info("Starting GitHub collector")

	ticker := time.NewTicker(c.config.PollInterval)
	defer ticker.Stop()

	// Initial collection
	if err := c.collectMetrics(ctx); err != nil {
		c.logger.WithError(err).Error("Initial metric collection failed")
	}

	for {
		select {
		case <-ctx.Done():
			c.logger.Info("GitHub collector stopped")
			return ctx.Err()
		case <-ticker.C:
			if err := c.collectMetrics(ctx); err != nil {
				c.logger.WithError(err).Error("Metric collection failed")
			}
		}
	}
}

// collectMetrics collects all GitHub metrics
func (c *Collector) collectMetrics(ctx context.Context) error {
	c.logger.Info("Collecting GitHub metrics")

	start := time.Now()

	// Collect metrics for each repository
	var wg sync.WaitGroup
	semaphore := make(chan struct{}, c.config.MaxConcurrent)

	for _, repo := range c.config.Repositories {
		wg.Add(1)
		go func(repository string) {
			defer wg.Done()

			semaphore <- struct{}{}        // Acquire
			defer func() { <-semaphore }() // Release

			if err := c.collectRepositoryMetrics(ctx, repository); err != nil {
				c.logger.WithError(err).WithField("repository", repository).Error("Failed to collect repository metrics")
			}
		}(repo)
	}

	wg.Wait()

	duration := time.Since(start)
	c.logger.WithField("duration", duration).Info("GitHub metrics collection completed")

	return nil
}

// collectRepositoryMetrics collects metrics for a specific repository
func (c *Collector) collectRepositoryMetrics(ctx context.Context, repoName string) error {
	c.logger.WithField("repository", repoName).Info("Collecting repository metrics")

	// Parse owner/repo
	owner, repo, err := c.parseRepository(repoName)
	if err != nil {
		return err
	}

	// Collect different types of metrics
	if err := c.collectPRMetrics(ctx, owner, repo); err != nil {
		c.logger.WithError(err).Error("Failed to collect PR metrics")
	}

	if err := c.collectIssueMetrics(ctx, owner, repo); err != nil {
		c.logger.WithError(err).Error("Failed to collect issue metrics")
	}

	if err := c.collectCommitMetrics(ctx, owner, repo); err != nil {
		c.logger.WithError(err).Error("Failed to collect commit metrics")
	}

	return nil
}

// collectPRMetrics collects pull request metrics
func (c *Collector) collectPRMetrics(ctx context.Context, owner, repo string) error {
	c.rateLimiter.Wait()

	// Get recent PRs
	opts := &github.PullRequestListOptions{
		State: "all",
		Sort:  "updated",
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}

	prs, _, err := c.client.PullRequests.List(ctx, owner, repo, opts)
	if err != nil {
		return fmt.Errorf("failed to list pull requests: %w", err)
	}

	var metrics []*pb.MetricRequest

	for _, pr := range prs {
		// Skip old PRs (only collect metrics for last 7 days)
		if pr.UpdatedAt != nil && time.Since(*pr.UpdatedAt) > 7*24*time.Hour {
			continue
		}

		// PR Review Time metric
		if pr.CreatedAt != nil && len(pr.RequestedReviewers) > 0 {
			c.rateLimiter.Wait()

			// Get reviews
			reviews, _, err := c.client.PullRequests.ListReviews(ctx, owner, repo, pr.GetNumber(), nil)
			if err == nil && len(reviews) > 0 {
				firstReview := reviews[0]
				if firstReview.SubmittedAt != nil && pr.CreatedAt != nil {
					reviewTime := firstReview.SubmittedAt.Sub(*pr.CreatedAt)

					metrics = append(metrics, &pb.MetricRequest{
						Type:      "pr_review_time",
						Value:     reviewTime.Seconds(),
						Timestamp: *firstReview.SubmittedAt,
						Source:    "github",
						Labels: map[string]string{
							"repo":   fmt.Sprintf("%s/%s", owner, repo),
							"author": pr.User.GetLogin(),
							"pr_id":  fmt.Sprintf("%d", pr.GetNumber()),
							"state":  pr.GetState(),
						},
					})
				}
			}
		}

		// PR Merge Time metric
		if pr.MergedAt != nil && pr.CreatedAt != nil {
			mergeTime := pr.MergedAt.Sub(*pr.CreatedAt)

			metrics = append(metrics, &pb.MetricRequest{
				Type:      "pr_merge_time",
				Value:     mergeTime.Seconds(),
				Timestamp: *pr.MergedAt,
				Source:    "github",
				Labels: map[string]string{
					"repo":   fmt.Sprintf("%s/%s", owner, repo),
					"author": pr.User.GetLogin(),
					"pr_id":  fmt.Sprintf("%d", pr.GetNumber()),
					"state":  pr.GetState(),
				},
			})
		}

		// PR Size metric
		if pr.Additions != nil && pr.Deletions != nil {
			prSize := float64(*pr.Additions + *pr.Deletions)

			metrics = append(metrics, &pb.MetricRequest{
				Type:      "pr_size",
				Value:     prSize,
				Timestamp: *pr.CreatedAt,
				Source:    "github",
				Labels: map[string]string{
					"repo":   fmt.Sprintf("%s/%s", owner, repo),
					"author": pr.User.GetLogin(),
					"pr_id":  fmt.Sprintf("%d", pr.GetNumber()),
					"state":  pr.GetState(),
				},
			})
		}
	}

	// Send metrics in batch
	if len(metrics) > 0 {
		_, err := c.metricsClient.RecordBatch(ctx, &pb.BatchMetricRequest{
			Metrics: metrics,
			BatchId: fmt.Sprintf("github-pr-%s-%s-%d", owner, repo, time.Now().Unix()),
		})
		if err != nil {
			return fmt.Errorf("failed to record PR metrics: %w", err)
		}

		c.logger.WithFields(logrus.Fields{
			"repository": fmt.Sprintf("%s/%s", owner, repo),
			"count":      len(metrics),
		}).Info("Recorded PR metrics")
	}

	return nil
}

// collectIssueMetrics collects issue resolution metrics
func (c *Collector) collectIssueMetrics(ctx context.Context, owner, repo string) error {
	c.rateLimiter.Wait()

	// Get recently closed issues
	opts := &github.IssueListByRepoOptions{
		State: "closed",
		Sort:  "updated",
		Since: time.Now().Add(-7 * 24 * time.Hour), // Last 7 days
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}

	issues, _, err := c.client.Issues.ListByRepo(ctx, owner, repo, opts)
	if err != nil {
		return fmt.Errorf("failed to list issues: %w", err)
	}

	var metrics []*pb.MetricRequest

	for _, issue := range issues {
		// Skip pull requests (they appear as issues in GitHub API)
		if issue.PullRequestLinks != nil {
			continue
		}

		if issue.ClosedAt != nil && issue.CreatedAt != nil {
			resolutionTime := issue.ClosedAt.Sub(*issue.CreatedAt)

			metrics = append(metrics, &pb.MetricRequest{
				Type:      "issue_resolution_time",
				Value:     resolutionTime.Seconds(),
				Timestamp: *issue.ClosedAt,
				Source:    "github",
				Labels: map[string]string{
					"repo":     fmt.Sprintf("%s/%s", owner, repo),
					"assignee": getAssigneeLogin(issue),
					"issue_id": fmt.Sprintf("%d", issue.GetNumber()),
					"priority": getPriority(issue),
				},
			})
		}
	}

	// Send metrics
	if len(metrics) > 0 {
		_, err := c.metricsClient.RecordBatch(ctx, &pb.BatchMetricRequest{
			Metrics: metrics,
			BatchId: fmt.Sprintf("github-issues-%s-%s-%d", owner, repo, time.Now().Unix()),
		})
		if err != nil {
			return fmt.Errorf("failed to record issue metrics: %w", err)
		}

		c.logger.WithFields(logrus.Fields{
			"repository": fmt.Sprintf("%s/%s", owner, repo),
			"count":      len(metrics),
		}).Info("Recorded issue metrics")
	}

	return nil
}

// collectCommitMetrics collects commit frequency metrics
func (c *Collector) collectCommitMetrics(ctx context.Context, owner, repo string) error {
	c.rateLimiter.Wait()

	// Get commits from last 7 days
	since := time.Now().Add(-7 * 24 * time.Hour)
	opts := &github.CommitsListOptions{
		Since: since,
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}

	commits, _, err := c.client.Repositories.ListCommits(ctx, owner, repo, opts)
	if err != nil {
		return fmt.Errorf("failed to list commits: %w", err)
	}

	// Group commits by author and day
	commitsByAuthorDay := make(map[string]map[string]int)

	for _, commit := range commits {
		if commit.Author == nil || commit.Commit == nil || commit.Commit.Author == nil {
			continue
		}

		author := commit.Author.GetLogin()
		day := commit.Commit.Author.Date.Format("2006-01-02")

		if commitsByAuthorDay[author] == nil {
			commitsByAuthorDay[author] = make(map[string]int)
		}
		commitsByAuthorDay[author][day]++
	}

	var metrics []*pb.MetricRequest

	// Create metrics for each author-day combination
	for author, dayCommits := range commitsByAuthorDay {
		for day, count := range dayCommits {
			dayTime, _ := time.Parse("2006-01-02", day)

			metrics = append(metrics, &pb.MetricRequest{
				Type:      "commit_frequency",
				Value:     float64(count),
				Timestamp: dayTime,
				Source:    "github",
				Labels: map[string]string{
					"repo":   fmt.Sprintf("%s/%s", owner, repo),
					"author": author,
					"date":   day,
				},
			})
		}
	}

	// Send metrics
	if len(metrics) > 0 {
		_, err := c.metricsClient.RecordBatch(ctx, &pb.BatchMetricRequest{
			Metrics: metrics,
			BatchId: fmt.Sprintf("github-commits-%s-%s-%d", owner, repo, time.Now().Unix()),
		})
		if err != nil {
			return fmt.Errorf("failed to record commit metrics: %w", err)
		}

		c.logger.WithFields(logrus.Fields{
			"repository": fmt.Sprintf("%s/%s", owner, repo),
			"count":      len(metrics),
		}).Info("Recorded commit metrics")
	}

	return nil
}

// Helper functions

func (c *Collector) parseRepository(repo string) (string, string, error) {
	// Simple parsing for "owner/repo" format
	// In production, you'd want more robust parsing
	parts := make([]string, 0)
	current := ""
	for _, char := range repo {
		if char == '/' {
			if current != "" {
				parts = append(parts, current)
				current = ""
			}
		} else {
			current += string(char)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}

	if len(parts) != 2 {
		return "", "", fmt.Errorf("invalid repository format: %s (expected: owner/repo)", repo)
	}

	return parts[0], parts[1], nil
}

func getAssigneeLogin(issue *github.Issue) string {
	if issue.Assignee != nil {
		return issue.Assignee.GetLogin()
	}
	return "unassigned"
}

func getPriority(issue *github.Issue) string {
	// Extract priority from labels
	for _, label := range issue.Labels {
		name := label.GetName()
		if len(name) > 8 && name[:8] == "priority" {
			return name
		}
	}
	return "normal"
}
