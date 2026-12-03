// Package clean is the charly plugin OWNING the externalized `charly clean` command — the
// build-artifact retention/prune surface — AND (K1-alpha core-minimization) the SHARED retention
// ENGINE itself (retention.go: image-tag / build-candy / check-run pruning + the --deep store-wide
// dangling-image purge + the charly-labeled image-tag inventory). The plugin owns the flag
// grammar, the category orchestration, the output, AND the engine. What it keeps is the local
// document's `section.operations.retention` (DESIGN D-STORE-16), read through kit.LocalRetention.
//
// Two capabilities: command:clean (the CLI) and verb:retention (the engine, invoked by peer
// plugins — candy/plugin-box's `box list tags`/post-build prune (listImageTags/pruneAfterBuild,
// #118) and candy/plugin-check's post-run prune — over InvokeProvider, the SAME peer-dispatch
// pattern verb:credential/verb:gpu/verb:tunnel use; NO core adapter remains (charly/
// retention_plugin.go, the former core-side listCharlyImageTags caller, is DELETED). clean is
// COMPILED-IN (charly.yml compiled_plugins): command:clean's Invoke(OpRun)
// (provider.go) runs in charly's process and gets the in-proc reverse channel that
// dispatchInProcCommand threads (Seam A), which `--store` needs to read the user configuration. The
// out-of-process placement fork/execs the binary → CliMain, which has NO reverse channel, so
// `--store` refuses there; every other category — the retention ones included, whose local
// document is a file read — works standalone. NewProvider()/NewMeta()/CliMain are the standard dual-mode
// command shape (mirror candy/plugin-migrate); NewMeta advertises both words so the compiled-in
// registry path (registerCompiledPlugin → resolve(class,word) → Invoke) dispatches either.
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

// NewProvider returns the clean provider.
func NewProvider() pb.ProviderServer { return &provider{} }

// NewMeta advertises command:clean (the CLI, dispatched via dispatchInProcCommand → Invoke(OpRun)
// with the threaded in-proc reverse channel) and verb:retention (the engine, invoked directly by
// core adapters / peer plugins — no authored plugin_input, mirroring verb:credential) — together
// with this plugin's OWN self-contained CUE schema (schema/clean.cue) served over Describe. There
// is NO schema-less plugin: the schema is the uniform surface every plugin presents.
func NewMeta() pb.PluginMetaServer {
	return sdk.NewMeta("2026.181.0001",
		[]sdk.ProvidedCapability{
			{Class: "command", Word: "clean"},
			{Class: "verb", Word: "retention"},
		},
		schemaFS)
}

// CliMain is the out-of-process CLI entrypoint (only reached when clean is NOT compiled in). Only
// `--store` needs the reverse channel (the user configuration) and refuses here; every other
// category runs standalone. The canonical placement is compiled-in (Invoke → provider.go), where
// the reverse channel is threaded.
func CliMain(args []string) int {
	if err := runCleanCLI(context.Background(), nil, args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
