package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeHub is coda-hub's queue API with a list of runs to hand out.
type fakeHub struct {
	t       *testing.T
	mu      sync.Mutex
	pending []Claimed
	claims  atomic.Int32
	// claimStatus answers claims when set (e.g. 401).
	claimStatus int
	// lostAfter makes heartbeats answer run_not_claimed (the run was canceled).
	lost    atomic.Bool
	results map[string]Result
	logs    map[string][]LogEntry
	beats   atomic.Int32
}

func newFakeHub(t *testing.T, runs ...Claimed) (*fakeHub, *Client) {
	h := &fakeHub{t: t, pending: runs, results: map[string]Result{}, logs: map[string][]LogEntry{}}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL, "coda_test", "default")
	if err != nil {
		t.Fatal(err)
	}
	return h, c
}

func (h *fakeHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer coda_test" || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, "/api/v1/workspaces/default/queue/")
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if path == "claim" {
		h.claims.Add(1)
		if h.claimStatus != 0 {
			w.WriteHeader(h.claimStatus)
			_, _ = w.Write([]byte(`{"error":"Invalid credentials."}`))
			return
		}
		if len(h.pending) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		run := h.pending[0]
		h.pending = h.pending[1:]
		_ = json.NewEncoder(w).Encode(run)
		return
	}
	runID, action, _ := strings.Cut(path, "/")
	if h.lost.Load() {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not claimed","code":"run_not_claimed"}`))
		return
	}
	switch action {
	case "heartbeat":
		h.beats.Add(1)
		w.WriteHeader(http.StatusNoContent)
	case "logs":
		var body struct {
			Entries []LogEntry `json:"entries"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		h.logs[runID] = append(h.logs[runID], body.Entries...)
		_, _ = w.Write([]byte(`{"added":1,"logCount":1}`))
	case "result":
		var res Result
		_ = json.NewDecoder(r.Body).Decode(&res)
		h.results[runID] = res
		_, _ = w.Write([]byte(`{}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (h *fakeHub) result(id string) (Result, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r, ok := h.results[id]
	return r, ok
}

func claimed(id, doc string) Claimed {
	c := Claimed{RunID: id, Attempt: 1, Revision: 1, Document: json.RawMessage(doc), HeartbeatTimeout: 3}
	c.Workflow.Name = "test"
	return c
}

// runWorker runs a worker until until() holds (or a timeout) and returns Run's error.
func runWorker(t *testing.T, c *Client, opts Options, until func() bool) error {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- New([]*Client{c}, opts).Run(ctx) }()
	deadline := time.Now().Add(10 * time.Second)
	for !until() && time.Now().Before(deadline) {
		select {
		case err := <-done:
			cancel()
			return err
		case <-time.After(20 * time.Millisecond):
		}
	}
	cancel()
	return <-done
}

const greet = `{"store":{"name":"world"},"secrets":{"key":"s3cret"},"operations":{"greet":{"entrypoint":true,"action":"string.upper","params":{"value":"hello ${store.name}"},"store":"greeting"}}}`

func TestWorkerExecutesAndReports(t *testing.T) {
	hub, c := newFakeHub(t, claimed("r1", greet), claimed("r2", `{"operations":{"bad":{"entrypoint":true,"action":"no.such.action"}}}`))
	err := runWorker(t, c, Options{Interval: 50 * time.Millisecond, Timeout: time.Minute}, func() bool {
		_, ok1 := hub.result("r1")
		_, ok2 := hub.result("r2")
		return ok1 && ok2
	})
	if err != nil {
		t.Fatal(err)
	}
	r1, _ := hub.result("r1")
	if r1.Status != StatusSucceeded || r1.Attempt != 1 || !strings.Contains(string(r1.Output), `"greeting":"HELLO WORLD"`) || strings.Contains(string(r1.Output), "s3cret") {
		t.Errorf("r1 %+v output %s", r1, r1.Output)
	}
	hub.mu.Lock()
	logs := hub.logs["r1"]
	hub.mu.Unlock()
	if len(logs) == 0 || logs[0].Seq != 1 || logs[len(logs)-1].Seq != int64(len(logs)) {
		t.Errorf("logs %+v", logs)
	}
	if r2, _ := hub.result("r2"); r2.Status != StatusFailed || r2.Error == "" {
		t.Errorf("r2 %+v", r2)
	}
}

func TestWorkerPollsEveryInterval(t *testing.T) {
	hub, c := newFakeHub(t)
	start := time.Now()
	_ = runWorker(t, c, Options{Interval: 100 * time.Millisecond, Timeout: time.Minute}, func() bool { return time.Since(start) > 550*time.Millisecond })
	if n := hub.claims.Load(); n < 4 || n > 8 {
		t.Errorf("%d claims in 550ms at a 100ms interval", n)
	}
}

func TestWorkerStopsLostRuns(t *testing.T) {
	sleep := `{"operations":{"wait":{"entrypoint":true,"action":"time.sleep","params":{"value":5000}}}}`
	hub, c := newFakeHub(t, claimed("slow", sleep))
	run := hub.pending[0]
	run.HeartbeatTimeout = 3 // heartbeats every second
	hub.pending[0] = run
	hub.lost.Store(true) // canceled in coda-hub: heartbeats answer run_not_claimed
	start := time.Now()
	_ = runWorker(t, c, Options{Interval: 50 * time.Millisecond, Timeout: time.Minute}, func() bool {
		return time.Since(start) > 2500*time.Millisecond
	})
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Errorf("the canceled run was not stopped: the worker took %s", elapsed)
	}
	if _, ok := hub.result("slow"); ok {
		t.Error("a lost run was reported")
	}
}

func TestWorkerTimeout(t *testing.T) {
	sleep := `{"operations":{"wait":{"entrypoint":true,"action":"time.sleep","params":{"value":5000}}}}`
	hub, c := newFakeHub(t, claimed("slow", sleep))
	_ = runWorker(t, c, Options{Interval: 50 * time.Millisecond, Timeout: 200 * time.Millisecond}, func() bool {
		_, ok := hub.result("slow")
		return ok
	})
	if r, _ := hub.result("slow"); r.Status != StatusTimeout {
		t.Errorf("result %+v", r)
	}
}

func TestWorkerUnauthorized(t *testing.T) {
	hub, c := newFakeHub(t)
	hub.claimStatus = http.StatusUnauthorized
	err := runWorker(t, c, Options{Interval: 50 * time.Millisecond, Timeout: time.Minute}, func() bool { return false })
	if err == nil || !strings.Contains(err.Error(), "not authorized") {
		t.Errorf("err %v", err)
	}
}

func TestNewClientURL(t *testing.T) {
	for _, hub := range []string{"http://h:8090", "http://h:8090/", "http://h:8090/api/v1"} {
		c, err := NewClient(hub, "t", "my ws")
		if err != nil || c.base != "http://h:8090/api/v1/workspaces/my%20ws/queue" {
			t.Errorf("%s: %v %v", hub, c, err)
		}
	}
	if _, err := NewClient("localhost:8090", "t", "w"); err == nil {
		t.Error("url without scheme accepted")
	}
}
