package script

import (
	"os"
	"testing"

	"github.com/yosev/coda-cli/internal/logger"
)

func TestMain(m *testing.M) {
	logger.Configure(logger.Options{Namespace: os.Getenv("DEBUG"), NamespaceSet: true})
	os.Exit(m.Run())
}
