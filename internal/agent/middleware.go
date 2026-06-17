package agent

import (
	"fmt"
	"net/http"
	"runtime/debug"
	"time"

	"goyave.dev/goyave/v5"

	"github.com/yosev/coda-cli/internal/logger"
)

// Origin opens the agent to every origin, with credentials: a designer served from
// anywhere can call it, also with basic auth in the agent url. It echoes the request's
// origin (credentials do not work with "*") and answers preflights before authentication
// (browsers send them without credentials), including Chrome's private network access
// check for pages on public origins calling a local agent.
//
// It runs after goyave's CORS middleware, which sets the allowed methods, headers and max
// age of preflights.
type Origin struct {
	goyave.Component
}

// Handle sets the origin headers and answers preflights.
func (m *Origin) Handle(next goyave.Handler) goyave.Handler {
	return func(response *goyave.Response, request *goyave.Request) {
		h := response.Header()
		if origin := request.Header().Get("Origin"); origin != "" {
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Add("Vary", "Origin")
		}
		if request.Method() == http.MethodOptions {
			if request.Header().Get("Access-Control-Request-Private-Network") == "true" {
				h.Set("Access-Control-Allow-Private-Network", "true")
			}
			response.WriteHeader(http.StatusNoContent)
			return
		}
		next(response, request)
	}
}

// AccessLog logs method, path, status and duration of every request at Log.Info, when
// Enabled.
//
// goyave's own logger is discarded (see New), so AccessLog also reports what goyave would
// have logged for a request: errors passed to response.Error (500s) and panics, with
// their stack trace, at Log.Error, also when not Enabled.
type AccessLog struct {
	goyave.Component
	Log     logger.Loggers
	Enabled bool
}

// Handle logs the request once it is done.
func (m *AccessLog) Handle(next goyave.Handler) goyave.Handler {
	return func(response *goyave.Response, request *goyave.Request) {
		start := time.Now()
		defer func() {
			if p := recover(); p != nil {
				m.logError(request, fmt.Sprintf("panic: %v\n%s", p, debug.Stack()))
				m.logAccess(request, http.StatusInternalServerError, start)
				panic(p) // goyave's recovery middleware answers with 500
			}
		}()

		next(response, request)

		if err := response.GetError(); err != nil {
			m.logError(request, err.String())
		}
		m.logAccess(request, response.GetStatus(), start)
	}
}

func (m *AccessLog) logAccess(request *goyave.Request, status int, start time.Time) {
	if m.Enabled {
		m.Log.Info("%s %s %d %s", request.Method(), request.Request().URL.Path, status, time.Since(start).Round(time.Millisecond))
	}
}

func (m *AccessLog) logError(request *goyave.Request, message string) {
	m.Log.Error("%s %s: %s", request.Method(), request.Request().URL.Path, message)
}
