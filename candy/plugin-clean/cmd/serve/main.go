// Command serve is the OUT-OF-PROCESS entrypoint for the clean command plugin: a thin shim serving
// the importable CharlyServer over go-plugin gRPC (the SAME server compiles INTO charly in-process
// via registerCompiledPlugin). In CLI mode CLIMain runs the command.
package main

import (
	clean "github.com/opencharly/plugin-clean/candy/plugin-clean"
	"github.com/opencharly/sdk"
)

func main() { sdk.Main(clean.NewServer(), clean.CLIMain) }
