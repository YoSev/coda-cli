package script

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const jsonScript = `{"operations": {"upper": {"entrypoint": true, "action": "string.upper", "params": {"value": "coda"}, "store": "out"}}}`

const yamlScript = `operations:
  upper:
    entrypoint: true
    action: string.upper
    params:
      value: coda
    store: out
`

func TestStripShebang(t *testing.T) {
	assert.Equal(t, "{}", StripShebang("#!/usr/bin/env coda jj\n{}"))
	assert.Equal(t, "{}", StripShebang("{}"))
	assert.Empty(t, StripShebang("#!/usr/bin/env coda jj"), "a shebang without newline must not panic")
}

func TestRun(t *testing.T) {
	for format, src := range map[Format]string{JSON: jsonScript, YAML: yamlScript} {
		t.Run(string(format), func(t *testing.T) {
			b, err := Run(format, src)
			require.NoError(t, err)
			assert.Contains(t, string(b), "CODA")
		})
	}
}

func TestRunInvalid(t *testing.T) {
	_, err := Run(JSON, "{not json")
	require.Error(t, err)
	_, err = Run("toml", "")
	require.Error(t, err)
}

func TestRunContextDeadline(_ *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	// Either outcome is valid when the script is instant, but an expired context must
	// never block.
	_, _ = RunContext(ctx, JSON, jsonScript)
}

func TestContentType(t *testing.T) {
	assert.Equal(t, "application/json", JSON.ContentType())
	assert.Equal(t, "application/yaml", YAML.ContentType())
}
