package clean

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/spec/spec"
)

// TestEffectiveRetention: the engine keeps what the caller's pre-resolved retention says (the local
// document's section.operations.retention, DESIGN D-STORE-16), an absent count stays absent (the
// category disabled), and a --keep override (> 0) replaces both counts.
func TestEffectiveRetention(t *testing.T) {
	cases := []struct {
		name            string
		req             spec.RetentionRequest
		wantImg, wantCR int
	}{
		{"no retention: both disabled", spec.RetentionRequest{}, 0, 0},
		{"the section's counts", spec.RetentionRequest{Retention: &spec.Retention{Image: new(3), CheckRun: new(5)}}, 3, 5},
		{"an absent count stays disabled", spec.RetentionRequest{Retention: &spec.Retention{CheckRun: new(2)}}, 0, 2},
		{"--keep replaces both", spec.RetentionRequest{Keep: 7, Retention: &spec.Retention{Image: new(3)}}, 7, 7},
		{"--keep 0 leaves the section", spec.RetentionRequest{Keep: 0, Retention: &spec.Retention{Image: new(3)}}, 3, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			eff := effectiveRetention(tc.req)
			if got := retainedCount(eff.Image); got != tc.wantImg {
				t.Errorf("image = %d, want %d", got, tc.wantImg)
			}
			if got := retainedCount(eff.CheckRun); got != tc.wantCR {
				t.Errorf("check_run = %d, want %d", got, tc.wantCR)
			}
		})
	}
}

// TestRunRetentionOutcome_EchoesAppliedRetention: the reply carries the counts the engine applied,
// so a caller reports the counts the engine applied rather than the ones it asked for.
func TestRunRetentionOutcome_EchoesAppliedRetention(t *testing.T) {
	dir := t.TempDir()
	out := runRetentionOutcome(spec.RetentionRequest{Dir: dir, Check: true, DryRun: true, Keep: 4,
		Retention: &spec.Retention{CheckRun: new(1)}}, cleanPlan{check: true}, storeBudget{})
	if out.Reply.Error != "" {
		t.Fatalf("check-only run failed: %s", out.Reply.Error)
	}
	if r := out.Reply.Retention; r == nil || retainedCount(r.CheckRun) != 4 || retainedCount(r.Image) != 4 {
		t.Fatalf("reply retention = %+v, want the applied --keep 4 for both counts", r)
	}
}

// TestRunCleanCLI_CheckReadsLocalSection drives `charly clean --check --dry-run` end to end over a
// real .check tree: the count it keeps is the local document's section.operations.retention
// (kit.LocalRetention), read with NO reverse channel (exec == nil, the out-of-process placement).
// Without a local document the category keeps nothing, so nothing is selected.
func TestRunCleanCLI_CheckReadsLocalSection(t *testing.T) {
	doc := filepath.Join(t.TempDir(), "charly.yml")
	t.Setenv(spec.DeployConfigEnv, doc)
	project := t.TempDir()
	for _, run := range []string{"2026.001.0100", "2026.002.0100", "2026.003.0100"} {
		if err := os.MkdirAll(filepath.Join(project, ".check", "bed", run), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(project)

	got := captureStdout(t, func() error { return runCleanCLI(context.Background(), nil, []string{"--check", "--dry-run"}) })
	if !strings.Contains(got, "check: would remove 0 run artifact(s) (retention.check_run=0, NOTES.md preserved)") {
		t.Fatalf("no local document: want nothing selected under a disabled count, got:\n%s", got)
	}

	if err := os.WriteFile(doc, []byte("section: {operations: {retention: {check_run: 1}}}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got = captureStdout(t, func() error { return runCleanCLI(context.Background(), nil, []string{"--check", "--dry-run"}) })
	if !strings.Contains(got, "check: would remove 2 run artifact(s) (retention.check_run=1, NOTES.md preserved)") {
		t.Fatalf("check_run: 1 must select the two older runs, got:\n%s", got)
	}
	for _, kept := range []string{"2026.001.0100", "2026.002.0100"} {
		if !strings.Contains(got, kept) {
			t.Errorf("the older run %s is not listed for removal:\n%s", kept, got)
		}
	}
	if strings.Contains(got, "2026.003.0100") {
		t.Errorf("the newest run is listed for removal:\n%s", got)
	}

	if err := os.WriteFile(doc, []byte("section: [not, a, mapping]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runCleanCLI(context.Background(), nil, []string{"--check", "--dry-run"}); err == nil {
		t.Fatal("an unreadable section must fail the retention category, never prune as if the section set nothing")
	}
}

func captureStdout(t *testing.T, fn func() error) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	ferr := fn()
	_ = w.Close()
	os.Stdout = orig
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	if ferr != nil {
		t.Fatalf("runCleanCLI: %v\n%s", ferr, buf.String())
	}
	return buf.String()
}
