package agent

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"time"

	"goyave.dev/goyave/v5"

	"github.com/yosev/coda-cli/internal/buildinfo"
	"github.com/yosev/coda-cli/internal/script"
)

// Controller handles the agent routes.
type Controller struct {
	goyave.Component
	// MaxBody is the maximum size of a script in bytes.
	MaxBody int64
	// Timeout bounds one execution.
	Timeout time.Duration
}

// Version is the body of GET /api/v1/version.
type Version struct {
	Version string `json:"version"`
	Coda    string `json:"coda"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

// RegisterRoutes registers the controller routes.
func (c *Controller) RegisterRoutes(router *goyave.Router) {
	router.Get("/api/v1/version", c.Version).Name("agent.version")
	router.Post("/coda/j", c.execute(script.JSON)).Name("agent.json")
	router.Post("/coda/y", c.execute(script.YAML)).Name("agent.yaml")
}

// Version returns the CLI and engine version; the designer's "Test" button calls it.
func (c *Controller) Version(response *goyave.Response, _ *goyave.Request) {
	response.JSON(http.StatusOK, Version{
		Version: buildinfo.Name + " " + buildinfo.Version,
		Coda:    engineVersion(),
		OS:      runtime.GOOS,
		Arch:    runtime.GOARCH,
	})
}

// execute runs the script in the request body and responds with the result. A failed
// execution answers 403 with {"error": "failed to execute coda", "message": "..."}.
func (c *Controller) execute(format script.Format) goyave.Handler {
	return func(response *goyave.Response, request *goyave.Request) {
		body, err := io.ReadAll(io.LimitReader(request.Request().Body, c.MaxBody+1))
		if err != nil {
			response.JSON(http.StatusBadRequest, errorBody("failed to read request body"))
			return
		}
		if int64(len(body)) > c.MaxBody {
			response.JSON(http.StatusRequestEntityTooLarge, errorBody("request body too large"))
			return
		}

		ctx, cancel := context.WithTimeout(request.Context(), c.Timeout)
		defer cancel()
		result, err := script.RunContext(ctx, format, string(body))
		if err != nil {
			response.JSON(http.StatusForbidden, map[string]string{
				"error":   "failed to execute coda",
				"message": err.Error(),
			})
			return
		}

		response.Header().Set("Content-Type", format.ContentType())
		response.WriteHeader(http.StatusOK)
		if _, err := response.Write(result); err != nil {
			response.Error(fmt.Errorf("write result: %w", err))
		}
	}
}

func errorBody(message string) map[string]string {
	return map[string]string{"error": message}
}

func engineVersion() string {
	return script.EngineVersion()
}
