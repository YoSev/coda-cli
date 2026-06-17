// Package worker is "coda worker": it polls coda-hub's run queue every interval, executes
// the runs it claims in coda and reports their logs and outcome back to coda-hub.
//
// Runs are triggered in coda-hub (UI, API, webhooks); a worker needs an API token with the
// scope runs:execute. While a run executes, the worker sends heartbeats; coda-hub requeues
// runs whose worker went silent. When coda-hub answers that the run is no longer claimed
// by this worker (canceled, or requeued after missed heartbeats), the execution is stopped
// and nothing is reported.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/yosev/coda"

	"github.com/yosev/coda-cli/internal/logger"
)

var log = logger.Worker

// Options configure a worker.
type Options struct {
	// Interval is the pause between polls while there is nothing to do.
	Interval time.Duration
	// Concurrency is the number of runs executed at once.
	Concurrency int
	// Timeout bounds one execution; the run is then reported as timed out.
	Timeout time.Duration
}

// maxLogBatch is the most log entries coda-hub takes per request.
const maxLogBatch = 1000

// Worker polls the queues of its clients (one per workspace).
type Worker struct {
	clients []*Client
	opts    Options
	slots   chan struct{}
	wg      sync.WaitGroup
}

// New creates a worker.
func New(clients []*Client, opts Options) *Worker {
	opts.Concurrency = max(1, opts.Concurrency)
	if opts.Interval <= 0 {
		opts.Interval = time.Second
	}
	return &Worker{clients: clients, opts: opts, slots: make(chan struct{}, opts.Concurrency)}
}

// Run polls until ctx is done, then waits for the runs still executing. It returns an
// error if coda-hub refuses the token or a workspace.
func (w *Worker) Run(ctx context.Context) error {
	defer w.wg.Wait()
	failing := map[string]bool{} // workspaces whose last poll failed, to log changes only
	for {
		claimedAny := false
		for _, c := range w.clients {
			// Claim as long as there are free slots and runs.
			for {
				select {
				case w.slots <- struct{}{}:
				case <-ctx.Done():
					return nil
				}
				run, err := c.Claim(ctx)
				if err != nil || run == nil {
					<-w.slots
				}
				if err != nil {
					if ctx.Err() != nil {
						return nil
					}
					if errors.Is(err, ErrUnauthorized) {
						return fmt.Errorf("workspace %q: %w", c.Workspace, err)
					}
					if !failing[c.Workspace] {
						log.Warn("workspace %q: polling coda-hub failed, retrying every %s: %v", c.Workspace, w.opts.Interval, err)
						failing[c.Workspace] = true
					}
					break
				}
				if failing[c.Workspace] {
					log.Info("workspace %q: coda-hub reachable again", c.Workspace)
					failing[c.Workspace] = false
				}
				if run == nil {
					break
				}
				claimedAny = true
				w.wg.Add(1)
				go func() {
					defer w.wg.Done()
					defer func() { <-w.slots }()
					w.execute(c, run)
				}()
			}
		}
		if claimedAny {
			continue // look for more right away
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(w.opts.Interval):
		}
	}
}

// execute runs a claimed run and reports it. It is not bound to the worker's context: a
// worker that is stopped finishes its runs.
func (w *Worker) execute(c *Client, run *Claimed) {
	name := fmt.Sprintf("run %s of %q (r%d, attempt %d)", run.RunID, run.Workflow.Name, run.Revision, run.Attempt)
	log.Info("%s: started", name)
	start := time.Now()

	ctx, cancel := context.WithTimeout(context.Background(), w.opts.Timeout)
	defer cancel()
	lost := make(chan struct{}) // closed when coda-hub took the run away
	stopHeartbeat := w.heartbeat(ctx, c, run, func() { close(lost); cancel() })

	output, logs, runErr := execute(ctx, run.Document)
	stopHeartbeat()
	duration := time.Since(start)

	select {
	case <-lost:
		log.Warn("%s: stopped after %s: canceled or requeued in coda-hub", name, duration.Round(time.Millisecond))
		return
	default:
	}

	result := Result{Attempt: run.Attempt, Status: StatusSucceeded, DurationMs: duration.Milliseconds(), Output: output}
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		result.Status, result.Error = StatusTimeout, fmt.Sprintf("the execution took longer than %s", w.opts.Timeout)
	case runErr != nil:
		result.Status, result.Error = StatusFailed, runErr.Error()
	}

	report := func(what string, send func(context.Context) error) bool {
		if err := retry(send); err != nil {
			if errors.Is(err, ErrNotClaimed) {
				log.Warn("%s: not reported, coda-hub took it away meanwhile", name)
			} else {
				log.Error("%s: reporting the %s failed: %v", name, what, err)
			}
			return false
		}
		return true
	}
	for i := 0; i < len(logs); i += maxLogBatch {
		batch := logs[i:min(i+maxLogBatch, len(logs))]
		if !report("logs", func(ctx context.Context) error { return c.Logs(ctx, run.RunID, run.Attempt, batch) }) {
			return
		}
	}
	if !report("result", func(ctx context.Context) error { return c.Result(ctx, run.RunID, result) }) {
		return
	}
	if result.Error != "" {
		log.Warn("%s: %s after %s: %s", name, result.Status, duration.Round(time.Millisecond), result.Error)
	} else {
		log.Info("%s: %s after %s", name, result.Status, duration.Round(time.Millisecond))
	}
}

// heartbeat sends heartbeats every third of the heartbeat timeout until the returned stop
// is called; it calls lost (once) when coda-hub no longer considers the run claimed.
func (w *Worker) heartbeat(ctx context.Context, c *Client, run *Claimed, lost func()) (stop func()) {
	every := max(time.Duration(run.HeartbeatTimeout)*time.Second/3, time.Second)
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			hctx, cancel := context.WithTimeout(ctx, every)
			err := c.Heartbeat(hctx, run.RunID, run.Attempt)
			cancel()
			if errors.Is(err, ErrNotClaimed) {
				lost()
				return
			}
			if err != nil && ctx.Err() == nil {
				log.Warn("run %s: heartbeat failed: %v", run.RunID, err)
			}
		}
	}()
	return func() {
		close(done)
		<-finished
	}
}

// execute runs a coda document and returns its output (secrets are never part of it), its
// log entries numbered from 1, and the error of the run.
func execute(ctx context.Context, document json.RawMessage) (output json.RawMessage, entries []LogEntry, err error) {
	c, err := coda.New().FromJson(string(document))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load the coda document: %w", err)
	}
	func() {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("panic: %v", p)
			}
		}()
		err = c.RunContext(ctx)
	}()
	if b, merr := c.Marshal(); merr == nil {
		output = b
	}
	entries = make([]LogEntry, 0, len(c.Logs))
	for i, l := range c.Logs {
		entries = append(entries, LogEntry{
			Seq: int64(i + 1), Time: l.Time, Type: string(l.Type), Message: l.Message, Outcome: string(l.Outcome),
			Error: l.Error, Operation: l.Operation, Action: l.Action, Name: l.Name, DurationMs: l.DurationMs, Async: l.Async,
		})
	}
	return output, entries, err
}

// retry calls send up to 5 times with growing pauses, unless coda-hub refuses for good.
func retry(send func(context.Context) error) error {
	var err error
	for attempt := range 5 {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt) * time.Second)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = send(ctx)
		cancel()
		if err == nil || errors.Is(err, ErrNotClaimed) || errors.Is(err, ErrUnauthorized) {
			return err
		}
	}
	return err
}
