package clean

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeEngine(t *testing.T, answers map[string]string) {
	t.Helper()
	saved := engineOutput
	t.Cleanup(func() { engineOutput = saved })
	engineOutput = func(_ string, args ...string) ([]byte, error) {
		out, ok := answers[args[0]]
		if !ok {
			return nil, errors.New("engine refused")
		}
		return []byte(out), nil
	}
}

// TestUnrecordedVolumes reports exactly the directories the engine does not list, with their size,
// and leaves every directory in place.
func TestUnrecordedVolumes(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"listed", "forgotten"} {
		if err := os.MkdirAll(filepath.Join(root, name, "_data"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "_data", "f"), []byte("12345"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fakeEngine(t, map[string]string{"info": root + "\n", "volume": "listed\n"})
	got, vols, err := unrecordedVolumes("podman")
	if err != nil {
		t.Fatal(err)
	}
	if got != root || len(vols) != 1 || vols[0] != (unrecordedVolume{Name: "forgotten", Bytes: 5}) {
		t.Fatalf("unrecorded = %q %+v, want forgotten with 5 bytes under %q", got, vols, root)
	}
	if out := strings.Join(volumeLines(got, vols), ""); !strings.Contains(out, "nothing is removed") || !strings.Contains(out, "forgotten") {
		t.Errorf("report = %q", out)
	}
	for _, name := range []string{"listed", "forgotten"} {
		if _, err := os.Stat(filepath.Join(root, name, "_data", "f")); err != nil {
			t.Errorf("%s was touched: %v", name, err)
		}
	}
}

// TestUnrecordedVolumes_RefusesWithoutTheEngine: an engine that cannot name its store or list its
// volumes is an error, never an empty listing.
func TestUnrecordedVolumes_RefusesWithoutTheEngine(t *testing.T) {
	for name, answers := range map[string]map[string]string{
		"no store": {"volume": ""},
		"no list":  {"info": t.TempDir()},
		"no path":  {"info": "<no value>", "volume": ""},
	} {
		fakeEngine(t, answers)
		if _, _, err := unrecordedVolumes("podman"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestVolumesCategoryRunsOnlyWhenNamed: a bare `charly clean` never walks the volume store.
func TestVolumesCategoryRunsOnlyWhenNamed(t *testing.T) {
	bare, err := cleanCategories(map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	named, err := cleanCategories(map[string]bool{"volumes": true})
	if err != nil {
		t.Fatal(err)
	}
	if bare.volumes || !named.volumes || named.images || named.check {
		t.Errorf("bare=%+v named=%+v", bare, named)
	}
}
