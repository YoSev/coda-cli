package cmd

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/yosev/coda-cli/internal/agent"
)

var serveOpts struct {
	host    string
	port    int
	auth    string
	maxBody int64
	timeout time.Duration
	quiet   bool
}

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "start an agent that executes coda scripts over http (e.g. for the coda designer)",
	Long: `Starts an http server that executes coda scripts, compatible with coda-hub's agent api:

  POST /coda/j          execute a coda script (json body), responds with the result
  POST /coda/y          execute a coda script (yaml body), responds with the result
  GET  /api/v1/version  cli and engine version (used by the designer to test the agent)

A failed execution answers 403 with {"error": "failed to execute coda", "message": "..."}.
CORS is open to every origin, so a designer served from anywhere can reach the agent.
Set --auth (or CODA_AUTH) to require basic auth; in the designer the agent url then
carries the credentials: http://user:pass@127.0.0.1:8091`,
	Example: `  coda serve
  coda serve --port 9000 --auth admin:secret
  coda serve --host 0.0.0.0`,
	Args: cobra.NoArgs,
	RunE: func(_ *cobra.Command, _ []string) error {
		opts := agent.Options{
			Host:      serveOpts.host,
			Port:      serveOpts.port,
			MaxBody:   serveOpts.maxBody,
			Timeout:   serveOpts.timeout,
			AccessLog: !serveOpts.quiet,
		}
		if serveOpts.auth != "" {
			user, pass, ok := strings.Cut(serveOpts.auth, ":")
			if !ok || user == "" {
				return fmt.Errorf("--auth must be user:pass")
			}
			opts.Username, opts.Password = user, pass
		}
		if opts.MaxBody <= 0 || opts.Timeout <= 0 {
			return fmt.Errorf("--max-body and --timeout must be positive")
		}

		server, err := agent.New(opts)
		if err != nil {
			return err
		}
		return agent.Run(server, opts.Username != "")
	},
}

func init() {
	f := serveCmd.Flags()
	f.StringVar(&serveOpts.host, "host", "127.0.0.1", "interface to listen on (0.0.0.0 for all)")
	f.IntVarP(&serveOpts.port, "port", "p", 8091, "port to listen on")
	f.StringVarP(&serveOpts.auth, "auth", "a", os.Getenv("CODA_AUTH"), "require basic auth, as user:pass (env CODA_AUTH)")
	f.Int64Var(&serveOpts.maxBody, "max-body", 10<<20, "maximum request body size in bytes")
	f.DurationVar(&serveOpts.timeout, "timeout", 5*time.Minute, "maximum duration of one execution request")
	f.BoolVarP(&serveOpts.quiet, "quiet", "q", false, "do not log requests")
	rootCmd.AddCommand(serveCmd)
}
