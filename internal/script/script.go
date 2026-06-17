// Package script loads and executes coda scripts, for the CLI commands and the agent.
package script

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yosev/coda"

	"github.com/yosev/coda-cli/internal/logger"
)

// Format is the notation of a coda script.
type Format string

// The supported formats.
const (
	JSON Format = "json"
	YAML Format = "yaml"
)

// ContentType is the MIME type of a script (or result) in this format.
func (f Format) ContentType() string {
	if f == YAML {
		return "application/yaml"
	}
	return "application/json"
}

// StripShebang removes a leading "#!..." line, so scripts can be executable files.
func StripShebang(src string) string {
	if !strings.HasPrefix(src, "#!") {
		return src
	}
	_, rest, _ := strings.Cut(src, "\n")
	return rest
}

// Run loads the script, executes it and returns the marshaled result.
func Run(format Format, src string) ([]byte, error) {
	start := time.Now()
	c, err := load(format, src)
	if err != nil {
		return nil, fmt.Errorf("failed to load coda script from %s: %w", format, err)
	}
	if err := c.Run(); err != nil {
		logger.Script.Debug("failed after %s: %v", time.Since(start).Round(time.Millisecond), err)
		return nil, err
	}
	b, err := c.Marshal()
	if err != nil {
		return nil, fmt.Errorf("failed to marshal coda script: %w", err)
	}
	logger.Script.Debug("finished after %s", time.Since(start).Round(time.Millisecond))
	return b, nil
}

// RunContext is Run, bounded by ctx. A panic of the engine is returned as an error. The
// engine cannot be canceled: when ctx is done first, RunContext returns and the script
// finishes in the background.
func RunContext(ctx context.Context, format Format, src string) ([]byte, error) {
	type outcome struct {
		b   []byte
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- outcome{err: fmt.Errorf("panic: %v", p)}
			}
		}()
		b, err := Run(format, src)
		done <- outcome{b, err}
	}()

	select {
	case o := <-done:
		return o.b, o.err
	case <-ctx.Done():
		return nil, fmt.Errorf("execution aborted: %w", ctx.Err())
	}
}

func load(format Format, src string) (*coda.Coda, error) {
	switch format {
	case JSON:
		return coda.New().FromJson(src)
	case YAML:
		return coda.New().FromYaml(src)
	default:
		return nil, fmt.Errorf("unknown format %q", format)
	}
}

// EngineVersion is the version of the coda engine, prefixed with "v".
func EngineVersion() string {
	return "v" + coda.VERSION
}
