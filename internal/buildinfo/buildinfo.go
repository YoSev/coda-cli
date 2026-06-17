// Package buildinfo holds build-time information about coda-cli.
package buildinfo

// Name of the product.
const Name = "coda-cli"

// Version is overridden at build time via -ldflags
// "-X github.com/yosev/coda-cli/internal/buildinfo.Version=...".
var Version = "dev"
