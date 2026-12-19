// Package clean is the charly plugin OWNING the `charly clean` command — the build-artifact
// retention/prune surface — and the retention ENGINE behind it (retention.go: image-tag / build-candy
// / check-run pruning, the --deep store-wide dangling-image purge and the charly-labeled image-tag
// inventory). It serves the `subcommand:clean` key's `run` row (the bidirectional terminal stream,
// DESIGN §4.2) and answers `describe` with sdk.Meta.
//
// What it keeps is the MACHINE's: its own section of the local document (D-STORE-2, D-STORE-16:
// `section.operations.retention`), read through the host `get config` row. No peer plugin calls
// into clean: check-run pruning is this command's work (the operations plugin owns the one `clean:`
// section, D-STORE-16).
package clean

import (
	"context"
	"embed"
	"fmt"
	"os"

	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
)

//go:embed schema/*.cue
var schemaFS embed.FS

// NewMeta returns the shared describe half of this plugin's CharlyServer: its subcommand capability
// (`subcommand:clean`) and the plugin's CUE schema.
func NewMeta() *sdk.Meta {
	return sdk.NewMeta(
		[]sdk.ProvidedCapability{{Class: "subcommand", Word: "clean"}},
		schemaFS)
}

// server serves the rows of the `subcommand` role this plugin provides: sdk.Meta answers
// `describe`, and Run serves the `run` row.
type server struct{ *sdk.Meta }

// NewServer is the plugin's CharlyServer: the one constructor the per-plugin cmd/serve passes to
// sdk.Main and a shared charly-lib registry names for this plugin.
func NewServer() pb.CharlyServer { return server{NewMeta()} }

// CLIMain is the command-mode entry point when the binary is executed directly (not in go-plugin
// serve mode): it runs the CLI with no host service, so categories that need one refuse loudly.
func CLIMain(args []string) int {
	if err := runCleanCLI(context.Background(), nil, args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
