package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/yosev/coda-cli/internal/logger"
	"github.com/yosev/coda-cli/internal/script"
	"github.com/yosev/coda-cli/internal/worker"
)

var workerOpts struct {
	hub         string
	token       string
	workspaces  []string
	interval    time.Duration
	concurrency int
	timeout     time.Duration
}

var workerCmd = &cobra.Command{
	Use:   "worker",
	Short: "execute the runs queued in coda-hub (polls its run queue)",
	Long: `Polls coda-hub's run queue every --interval and executes the runs triggered there (in
the UI, through the API or by webhooks): claims a run, executes it in coda while sending
heartbeats, and reports its logs and outcome to coda-hub.

Needs an API token with the scope runs:execute (pass it via CODA_HUB_TOKEN rather than
--token, so it does not show in the process list). Runs that are canceled in coda-hub,
or that coda-hub requeued because heartbeats did not arrive, are stopped and not
reported. On SIGINT/SIGTERM the worker stops polling and finishes the runs it executes.

Runs execute with this user's permissions (os.exec, file.*, ...), like "coda serve".`,
	Example: `  CODA_HUB_TOKEN=coda_… coda worker --hub http://localhost:8090
  coda worker --hub https://coda.example.com --workspace default --workspace billing --concurrency 4`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		o := workerOpts
		if o.hub == "" {
			return fmt.Errorf("--hub (or CODA_HUB_URL) is required, e.g. http://localhost:8090")
		}
		if o.token == "" {
			return fmt.Errorf("--token (or CODA_HUB_TOKEN) is required: an API token with the scope runs:execute")
		}
		if o.interval <= 0 || o.timeout <= 0 || o.concurrency < 1 {
			return fmt.Errorf("--interval and --timeout must be positive, --concurrency at least 1")
		}
		var clients []*worker.Client
		for _, ws := range o.workspaces {
			if ws = strings.TrimSpace(ws); ws == "" {
				continue
			}
			c, err := worker.NewClient(o.hub, o.token, ws)
			if err != nil {
				return err
			}
			clients = append(clients, c)
		}
		if len(clients) == 0 {
			return fmt.Errorf("--workspace must name at least one workspace")
		}

		ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		logger.App.Info("coda worker polling %s every %s (workspaces %s, %d at once, engine %s)",
			o.hub, o.interval, strings.Join(o.workspaces, ", "), o.concurrency, script.EngineVersion())
		err := worker.New(clients, worker.Options{Interval: o.interval, Concurrency: o.concurrency, Timeout: o.timeout}).Run(ctx)
		if err == nil {
			logger.App.Info("stopped")
		}
		return err
	},
}

func init() {
	f := workerCmd.Flags()
	f.StringVar(&workerOpts.hub, "hub", os.Getenv("CODA_HUB_URL"), "coda-hub url, e.g. http://localhost:8090 (env CODA_HUB_URL)")
	f.StringVar(&workerOpts.token, "token", os.Getenv("CODA_HUB_TOKEN"), "API token with the scope runs:execute (env CODA_HUB_TOKEN)")
	f.StringSliceVarP(&workerOpts.workspaces, "workspace", "w", envList("CODA_HUB_WORKSPACE", "default"), "workspace(s) to take runs from, repeatable or comma separated (env CODA_HUB_WORKSPACE)")
	f.DurationVar(&workerOpts.interval, "interval", time.Second, "pause between polls while the queue is empty")
	f.IntVarP(&workerOpts.concurrency, "concurrency", "c", 1, "number of runs executed at once")
	f.DurationVar(&workerOpts.timeout, "timeout", 5*time.Minute, "maximum duration of one run (then reported as timeout)")
	rootCmd.AddCommand(workerCmd)
}

// envList reads a comma separated env var, def if it is unset.
func envList(name, def string) []string {
	v := os.Getenv(name)
	if v == "" {
		v = def
	}
	return strings.Split(v, ",")
}
