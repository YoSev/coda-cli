// Package agent is the HTTP server of "coda serve": it executes coda scripts and is
// compatible with coda-hub's agent API, so the coda designer can run drafts on it.
package agent

import (
	"fmt"
	"math"
	"time"

	"goyave.dev/goyave/v5"
	"goyave.dev/goyave/v5/auth"
	"goyave.dev/goyave/v5/config"
	"goyave.dev/goyave/v5/cors"
	goyaveslog "goyave.dev/goyave/v5/slog"
	"goyave.dev/goyave/v5/util/errors"

	"github.com/yosev/coda-cli/internal/buildinfo"
	"github.com/yosev/coda-cli/internal/logger"
)

// Options configure the agent.
type Options struct {
	// Host is the interface to listen on.
	Host string
	// Port to listen on.
	Port int
	// Username and Password require basic auth when Username is set.
	Username string
	Password string
	// MaxBody is the maximum size of a script in bytes.
	MaxBody int64
	// Timeout bounds one execution.
	Timeout time.Duration
	// AccessLog logs every request (at info level).
	AccessLog bool
}

// New creates the agent server with its routes registered.
func New(opts Options) (*goyave.Server, error) {
	cfg := config.LoadDefault()
	cfg.Set("app.name", buildinfo.Name)
	cfg.Set("app.environment", "production")
	cfg.Set("app.debug", false) // no error details in 500 responses
	cfg.Set("server.host", opts.Host)
	cfg.Set("server.port", opts.Port)
	cfg.Set("server.writeTimeout", seconds(opts.Timeout+10*time.Second))
	if opts.Username != "" {
		cfg.Set("auth.basic.username", opts.Username)
		cfg.Set("auth.basic.password", opts.Password)
	}

	server, err := goyave.New(goyave.Options{
		Config: cfg,
		// goyave's own logs are discarded: all output is coda-cli's debugo logging.
		// Request errors and panics are logged by the AccessLog.
		Logger: goyaveslog.DiscardLogger(),
	})
	if err != nil {
		return nil, describe(err)
	}

	server.RegisterRoutes(func(_ *goyave.Server, router *goyave.Router) {
		register(router, opts)
	})
	return server, nil
}

func register(router *goyave.Router, opts Options) {
	// goyave's CORS answers "*" without credentials; Origin echoes the origin instead and
	// answers preflights, which therefore pass through (OptionsPassthrough).
	router.CORS(&cors.Options{
		AllowedOrigins:     []string{"*"},
		AllowedMethods:     []string{"GET", "POST"},
		MaxAge:             10 * time.Minute,
		OptionsPassthrough: true,
	})
	router.GlobalMiddleware(&Origin{})
	router.GlobalMiddleware(&AccessLog{Log: logger.HTTP, Enabled: opts.AccessLog})
	if opts.Username != "" {
		router.GlobalMiddleware(auth.ConfigBasicAuthWithRealm("coda"))
		router.SetMeta(auth.MetaAuth, true)
	}
	router.Controller(&Controller{MaxBody: opts.MaxBody, Timeout: opts.Timeout})
}

// Run starts the server and blocks until it is stopped (SIGINT, SIGTERM).
func Run(server *goyave.Server, authenticated bool) error {
	server.RegisterSignalHook()
	server.RegisterStartupHook(func(s *goyave.Server) {
		mode := "no auth"
		if authenticated {
			mode = "basic auth"
		}
		logger.App.Info("coda agent listening on %s (%s, engine %s)", s.BaseURL(), mode, engineVersion())
		logger.App.Info("designer agent url: %s/coda/j", s.BaseURL())
	})
	server.RegisterShutdownHook(func(_ *goyave.Server) {
		logger.App.Info("shutting down")
	})
	if err := server.Start(); err != nil {
		return describe(err)
	}
	return nil
}

func seconds(d time.Duration) int {
	return int(math.Ceil(d.Seconds()))
}

func describe(err error) error {
	if e, ok := err.(*errors.Error); ok {
		return fmt.Errorf("%s", e.String())
	}
	return err
}
