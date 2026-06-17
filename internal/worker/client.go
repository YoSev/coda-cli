package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yosev/coda-cli/internal/buildinfo"
)

// Claimed is a run claimed from coda-hub's queue (POST .../queue/claim).
type Claimed struct {
	RunID    string `json:"runId"`
	Attempt  int    `json:"attempt"`
	Workflow struct {
		ID   uint   `json:"id"`
		Name string `json:"name"`
	} `json:"workflow"`
	Revision int `json:"revision"`
	// Document is the coda document to execute, secrets included.
	Document json.RawMessage `json:"document"`
	// HeartbeatTimeout is the number of seconds without heartbeat after which coda-hub
	// requeues the run.
	HeartbeatTimeout int `json:"heartbeatTimeout"`
}

// LogEntry is a log entry as coda-hub takes it.
type LogEntry struct {
	Seq        int64     `json:"seq"`
	Time       time.Time `json:"time"`
	Type       string    `json:"type"`
	Message    string    `json:"message"`
	Outcome    string    `json:"outcome,omitempty"`
	Error      string    `json:"error,omitempty"`
	Operation  string    `json:"operation,omitempty"`
	Action     string    `json:"action,omitempty"`
	Name       string    `json:"name,omitempty"`
	DurationMs float64   `json:"durationMs,omitempty"`
	Async      bool      `json:"async,omitempty"`
}

// Result is the outcome of a run as coda-hub takes it.
type Result struct {
	Attempt    int             `json:"attempt"`
	Status     string          `json:"status"`
	Error      string          `json:"error,omitempty"`
	DurationMs int64           `json:"durationMs"`
	Output     json.RawMessage `json:"output,omitempty"`
}

// Outcomes a worker reports (Result.Status).
const (
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusTimeout   = "timeout"
)

var (
	// ErrNotClaimed is returned when coda-hub no longer considers the run claimed by this
	// attempt (requeued, canceled or finished): stop executing it.
	ErrNotClaimed = errors.New("the run is not claimed by this worker anymore")
	// ErrUnauthorized is returned for 401 and 403 (the token is wrong, expired, lacks the
	// scope runs:execute or the workspace) and for an unknown workspace.
	ErrUnauthorized = errors.New("not authorized")
)

// Client calls coda-hub's queue API of one workspace.
type Client struct {
	// base is ".../api/v1/workspaces/{workspace}/queue".
	base      string
	token     string
	http      *http.Client
	Workspace string
}

// NewClient creates a client. hub is coda-hub's URL, with or without /api/v1.
func NewClient(hub, token, workspace string) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(hub, "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("invalid coda-hub url %q: use e.g. http://localhost:8090", hub)
	}
	api := u.String()
	if !strings.HasSuffix(api, "/api/v1") {
		api += "/api/v1"
	}
	return &Client{
		base:      api + "/workspaces/" + url.PathEscape(workspace) + "/queue",
		token:     token,
		http:      &http.Client{Timeout: 30 * time.Second},
		Workspace: workspace,
	}, nil
}

// Claim claims the next pending run, nil if there is none.
func (c *Client) Claim(ctx context.Context) (*Claimed, error) {
	var claimed Claimed
	status, err := c.post(ctx, "/claim", nil, &claimed)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNoContent {
		return nil, nil
	}
	return &claimed, nil
}

// Heartbeat tells coda-hub the run is still executed.
func (c *Client) Heartbeat(ctx context.Context, runID string, attempt int) error {
	_, err := c.post(ctx, "/"+url.PathEscape(runID)+"/heartbeat", map[string]int{"attempt": attempt}, nil)
	return err
}

// Logs sends log entries of the run (at most 1000).
func (c *Client) Logs(ctx context.Context, runID string, attempt int, entries []LogEntry) error {
	_, err := c.post(ctx, "/"+url.PathEscape(runID)+"/logs", map[string]any{"attempt": attempt, "entries": entries}, nil)
	return err
}

// Result reports the outcome of the run.
func (c *Client) Result(ctx context.Context, runID string, r Result) error {
	_, err := c.post(ctx, "/"+url.PathEscape(runID)+"/result", r, nil)
	return err
}

// apiError is coda-hub's error body.
type apiError struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func (c *Client) post(ctx context.Context, path string, body, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("User-Agent", buildinfo.Name+"/"+buildinfo.Version)
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return res.StatusCode, err
	}
	switch {
	case res.StatusCode == http.StatusNoContent:
		return res.StatusCode, nil
	case res.StatusCode >= 200 && res.StatusCode < 300:
		if out != nil {
			if err := json.Unmarshal(data, out); err != nil {
				return res.StatusCode, fmt.Errorf("unexpected response from coda-hub: %w", err)
			}
		}
		return res.StatusCode, nil
	}
	var e apiError
	_ = json.Unmarshal(data, &e)
	switch {
	case e.Code == "run_not_claimed":
		return res.StatusCode, ErrNotClaimed
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden || e.Code == "workspace_not_found":
		return res.StatusCode, fmt.Errorf("%w (%d): %s", ErrUnauthorized, res.StatusCode, e.Error)
	case e.Error != "":
		return res.StatusCode, fmt.Errorf("coda-hub answered %d: %s", res.StatusCode, e.Error)
	}
	return res.StatusCode, fmt.Errorf("coda-hub answered %d", res.StatusCode)
}
