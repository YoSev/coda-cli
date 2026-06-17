// Package logger configures debugo (github.com/yosev/debugo) and declares the logging
// areas of coda-cli.
//
// Every log line has a level and an area, both part of its debugo namespace:
// "<level>:coda:cli:<area>", e.g. "debug:coda:cli:http". Use the area's level
// functions: logger.HTTP.Info("..."), logger.Script.Error("..."). Which lines are printed is
// controlled by --debug or the DEBUG env var:
//
//	error:*,warn:*           only warnings and errors
//	*:coda:cli:http          everything of one area
//	*:coda:*,-debug:*        all levels but debug (the default)
package logger

import (
	"os"
	"strings"

	"github.com/yosev/debugo"
)

// Root is the area prefix of every logger.
const Root = "coda:cli"

// DefaultNamespace prints every level but debug of all areas.
const DefaultNamespace = "*:coda:*,-debug:*"

// Levels, from least to most important. They are the first part of the namespace.
const (
	LevelDebug = "debug"
	LevelInfo  = "info"
	LevelWarn  = "warn"
	LevelError = "error"
)

// Options configure debugo. Empty values fall back to env vars, then defaults.
type Options struct {
	// Namespace pattern to enable (env DEBUG, default DefaultNamespace).
	Namespace string
	// NamespaceSet marks Namespace as explicitly given, so "" disables output instead of
	// falling back to DEBUG or the default.
	NamespaceSet bool
	// Format is "plain" or "json" (env DEBUG_FORMAT).
	Format string
}

// Configure applies the global debugo settings. Call it once at startup.
func Configure(opts Options) {
	namespace := DefaultNamespace
	if opts.NamespaceSet {
		namespace = opts.Namespace
	} else if env, ok := os.LookupEnv("DEBUG"); ok {
		namespace = env
	}
	debugo.SetNamespace(namespace)

	format := opts.Format
	if format == "" {
		format = os.Getenv("DEBUG_FORMAT")
	}
	if strings.EqualFold(format, string(debugo.JSON)) {
		debugo.SetFormat(debugo.JSON)
		debugo.SetTimestamp(&debugo.Timestamp{Format: "2006-01-02T15:04:05.000Z07:00"})
	} else {
		debugo.SetFormat(debugo.Plain)
		debugo.SetTimestamp(&debugo.Timestamp{Format: "15:04:05.000"})
	}

	debugo.SetOutput(os.Stderr)
	debugo.SetUseColors(useColors())
}

// Loggers logs one area at four levels, each a printf-like function.
type Loggers struct {
	// Debug is for details while developing (off by default).
	Debug func(format string, v ...any)
	// Info is for normal operation: startup, changes, ...
	Info func(format string, v ...any)
	// Warn is for things that need attention but are handled.
	Warn func(format string, v ...any)
	// Error is for failures.
	Error func(format string, v ...any)
}

// NewLoggers creates the loggers of an area: namespaces "<level>:<area>".
func NewLoggers(area string) Loggers {
	at := func(level string) func(string, ...any) {
		d := debugo.New(level + ":" + area)
		return func(format string, v ...any) { d.Debugf(format, v...) }
	}
	return Loggers{Debug: at(LevelDebug), Info: at(LevelInfo), Warn: at(LevelWarn), Error: at(LevelError)}
}

// useColors honors NO_COLOR / DEBUG_COLORS and disables colors when stderr is not a terminal.
func useColors() bool {
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	switch strings.ToLower(os.Getenv("DEBUG_COLORS")) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	info, err := os.Stderr.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// The areas.
var (
	// App logs startup, configuration, shutdown.
	App = NewLoggers(Root + ":app")
	// HTTP logs the access log of the agent, request errors and panics.
	HTTP = NewLoggers(Root + ":http")
	// Script logs the execution of coda scripts.
	Script = NewLoggers(Root + ":script")
	// Worker logs polling coda-hub's run queue and the runs it executes.
	Worker = NewLoggers(Root + ":worker")
)
