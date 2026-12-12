package clean

// volumes.go — the `volumes` category: REPORT the directories under the engine's volume store that
// the engine has no record of. It removes nothing and has no way to: with `transient_store = true`
// the engine forgets its volume records at reboot while the directories stay, so an unrecorded
// directory can hold a live deployment's data.

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/opencharly/sdk/kit"
)

// engineOutput runs one read-only engine query. It is a package var so a test can stand in for the
// engine.
var engineOutput = func(engineBin string, args ...string) ([]byte, error) {
	return exec.Command(engineBin, args...).Output()
}

// unrecordedVolume is one directory of the volume store that no engine record names.
type unrecordedVolume struct {
	Name  string
	Bytes int64
	// Partial is set when part of the tree could not be read, so Bytes is a lower bound.
	Partial bool
}

// unrecordedVolumes lists the unrecorded directories of the engine's volume store. An engine that
// cannot say where its store is, or what it records, is an error: without both, every directory
// would look unrecorded.
func unrecordedVolumes(engineBin string) (string, []unrecordedVolume, error) {
	rootOut, err := engineOutput(engineBin, "info", "--format", "{{.Store.VolumePath}}")
	if err != nil {
		return "", nil, fmt.Errorf("volumes: %s cannot say where its volume store is: %w", engineBin, err)
	}
	root := strings.TrimSpace(string(rootOut))
	if !filepath.IsAbs(root) {
		return "", nil, fmt.Errorf("volumes: %s names no volume store (%q)", engineBin, root)
	}
	listOut, err := engineOutput(engineBin, "volume", "ls", "--quiet")
	if err != nil {
		return "", nil, fmt.Errorf("volumes: %s cannot list its volumes: %w", engineBin, err)
	}
	recorded := map[string]bool{}
	for name := range strings.FieldsSeq(string(listOut)) {
		recorded[name] = true
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", nil, fmt.Errorf("volumes: read the volume store %s: %w", root, err)
	}
	var out []unrecordedVolume
	for _, e := range entries {
		if !e.IsDir() || recorded[e.Name()] {
			continue
		}
		bytes, partial := treeSize(filepath.Join(root, e.Name()))
		out = append(out, unrecordedVolume{Name: e.Name(), Bytes: bytes, Partial: partial})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return root, out, nil
}

// treeSize sums the regular files under dir. A file or directory it cannot read (a rootless
// volume's files belong to mapped users) makes the sum a lower bound, which it reports.
func treeSize(dir string) (total int64, partial bool) {
	walkErr := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			partial = true
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			partial = true
			return nil
		}
		total += info.Size()
		return nil
	})
	return total, partial || walkErr != nil
}

// volumeLines renders the report.
func volumeLines(root string, vols []unrecordedVolume) []string {
	lines := []string{fmt.Sprintf("volumes: %d director(ies) under %s that the engine does not list; nothing is removed\n", len(vols), root)}
	for _, v := range vols {
		size := kit.HumanBytes(v.Bytes)
		if v.Partial {
			size = "at least " + size
		}
		lines = append(lines, fmt.Sprintf("  %s (%s)\n", v.Name, size))
	}
	return lines
}
