package clean

import (
	"os"
	"strings"
	"testing"
)

// TestPluginCandyIsAtTheRepositoryRoot pins DESIGN §4.1: the plugin candy sits at the root of its
// repository, its `module:` is the Go module the root go.mod declares, it provides the one
// `subcommand: clean` word, and no second manifest lives in a nested candy directory.
func TestPluginCandyIsAtTheRepositoryRoot(t *testing.T) {
	manifest, err := os.ReadFile("charly.yml")
	if err != nil {
		t.Fatalf("the plugin candy must be charly.yml at the repository root: %v", err)
	}
	gomod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	const module = "github.com/opencharly/plugin-clean"
	if !strings.Contains(string(manifest), "module: "+module+"\n") {
		t.Errorf("charly.yml must declare `module: %s`", module)
	}
	if !strings.Contains(string(manifest), "subcommand: {clean: {}}") {
		t.Error("charly.yml must provide the one `subcommand: {clean: {}}` word")
	}
	if !strings.HasPrefix(string(gomod), "module "+module+"\n") {
		t.Errorf("go.mod must declare `module %s`, got %q", module, strings.SplitN(string(gomod), "\n", 2)[0])
	}
	if _, err := os.Stat("candy"); err == nil {
		t.Error("no nested candy/ directory may hold a second manifest: one plugin candy per repository")
	}
	if strings.Contains(string(manifest), "providers:") {
		t.Error("the retired `plugin.providers` declaration must not return: `provide:` is the manifest")
	}
}
