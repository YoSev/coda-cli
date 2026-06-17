package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"goyave.dev/goyave/v5"
)

const jsonScript = `{"operations": {"upper": {"entrypoint": true, "action": "string.upper", "params": {"value": "coda"}, "store": "out"}}}`

func newServer(t *testing.T, opts Options) *goyave.Server {
	t.Helper()
	if opts.MaxBody == 0 {
		opts.MaxBody = 1 << 20
	}
	if opts.Timeout == 0 {
		opts.Timeout = time.Minute
	}
	server, err := New(opts)
	require.NoError(t, err)
	return server
}

// result is a response, read and closed.
type result struct {
	Code   int
	Header http.Header
	Body   string
}

func do(server *goyave.Server, req *http.Request) result {
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)
	return result{Code: rec.Code, Header: rec.Header(), Body: rec.Body.String()}
}

func TestVersion(t *testing.T) {
	res := do(newServer(t, Options{}), httptest.NewRequest(http.MethodGet, "/api/v1/version", nil))
	require.Equal(t, http.StatusOK, res.Code)
	var v Version
	require.NoError(t, json.Unmarshal([]byte(res.Body), &v))
	assert.True(t, strings.HasPrefix(v.Version, "coda-cli "))
	assert.True(t, strings.HasPrefix(v.Coda, "v"))
}

func TestExecute(t *testing.T) {
	server := newServer(t, Options{})

	res := do(server, httptest.NewRequest(http.MethodPost, "/coda/j", strings.NewReader(jsonScript)))
	assert.Equal(t, http.StatusOK, res.Code)
	assert.Equal(t, "application/json", res.Header.Get("Content-Type"))
	assert.Contains(t, res.Body, "CODA")

	yaml := "operations:\n  upper:\n    entrypoint: true\n    action: string.upper\n    params:\n      value: coda\n    store: out\n"
	res = do(server, httptest.NewRequest(http.MethodPost, "/coda/y", strings.NewReader(yaml)))
	assert.Equal(t, http.StatusOK, res.Code)
	assert.Equal(t, "application/yaml", res.Header.Get("Content-Type"))
	assert.Contains(t, res.Body, "CODA")
}

func TestExecuteFailure(t *testing.T) {
	res := do(newServer(t, Options{}), httptest.NewRequest(http.MethodPost, "/coda/j", strings.NewReader("{broken")))
	assert.Equal(t, http.StatusForbidden, res.Code)
	var e map[string]string
	require.NoError(t, json.Unmarshal([]byte(res.Body), &e))
	assert.Equal(t, "failed to execute coda", e["error"])
	assert.NotEmpty(t, e["message"])
}

func TestExecuteTooLarge(t *testing.T) {
	res := do(newServer(t, Options{MaxBody: 10}), httptest.NewRequest(http.MethodPost, "/coda/j", strings.NewReader(jsonScript)))
	assert.Equal(t, http.StatusRequestEntityTooLarge, res.Code)
}

func TestNotFound(t *testing.T) {
	res := do(newServer(t, Options{}), httptest.NewRequest(http.MethodGet, "/nope", nil))
	assert.Equal(t, http.StatusNotFound, res.Code)
}

func TestAuth(t *testing.T) {
	server := newServer(t, Options{Username: "u", Password: "p"})

	res := do(server, httptest.NewRequest(http.MethodGet, "/api/v1/version", nil))
	assert.Equal(t, http.StatusUnauthorized, res.Code)
	assert.Contains(t, res.Header.Get("WWW-Authenticate"), "Basic")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	req.SetBasicAuth("u", "wrong")
	assert.Equal(t, http.StatusUnauthorized, do(server, req).Code)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	req.SetBasicAuth("u", "p")
	assert.Equal(t, http.StatusOK, do(server, req).Code)
}

func TestCORS(t *testing.T) {
	server := newServer(t, Options{Username: "u", Password: "p"})

	// Preflights are answered before auth, with the origin echoed and private network
	// access allowed.
	req := httptest.NewRequest(http.MethodOptions, "/coda/j", nil)
	req.Header.Set("Origin", "https://designer.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization, content-type")
	req.Header.Set("Access-Control-Request-Private-Network", "true")
	res := do(server, req)
	assert.Equal(t, http.StatusNoContent, res.Code)
	assert.Equal(t, "https://designer.example", res.Header.Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "true", res.Header.Get("Access-Control-Allow-Credentials"))
	assert.Equal(t, "true", res.Header.Get("Access-Control-Allow-Private-Network"))
	assert.Contains(t, res.Header.Get("Access-Control-Allow-Methods"), "POST")
	assert.Contains(t, strings.ToLower(res.Header.Get("Access-Control-Allow-Headers")), "authorization")

	// Actual requests echo the origin too.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	req.Header.Set("Origin", "https://designer.example")
	req.SetBasicAuth("u", "p")
	res = do(server, req)
	assert.Equal(t, http.StatusOK, res.Code)
	assert.Equal(t, "https://designer.example", res.Header.Get("Access-Control-Allow-Origin"))
}
