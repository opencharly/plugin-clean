package clean

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"google.golang.org/grpc"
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

// fakeConfigHost is a host service whose `get config` row answers this plugin's section of the
// local document (D-STORE-2): the caller's section, or a host error.
type fakeConfigHost struct {
	pb.CharlyClient
	section spec.Opaque
	errMsg  string
}

func (f fakeConfigHost) Get(_ context.Context, _ *pb.GetInput, _ ...grpc.CallOption) (*pb.GetOutput, error) {
	if f.errMsg != "" {
		e, _ := json.Marshal(map[string]string{"code": "invalid", "message": f.errMsg})
		return &pb.GetOutput{ErrorJson: e}, nil
	}
	sec := f.section
	out, err := json.Marshal(spec.StoreValueWire{Config: &sec})
	if err != nil {
		return nil, err
	}
	return &pb.GetOutput{Get: out}, nil
}

// TestRunCleanCLI_CheckReadsLocalSection drives `charly clean --check --dry-run` end to end over a
// real .check tree: the count it keeps is its section of the local document
// (section.operations.retention, DESIGN D-STORE-2, D-STORE-16), read through the host `get config`
// row. A section with no count keeps nothing; a malformed section fails the category loudly.
func TestRunCleanCLI_CheckReadsLocalSection(t *testing.T) {
	project := t.TempDir()
	for _, run := range []string{"2026.001.0100", "2026.002.0100", "2026.003.0100"} {
		if err := os.MkdirAll(filepath.Join(project, ".check", "bed", run), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(project)

	execFor := func(section spec.Opaque, errMsg string) *sdk.Executor {
		return sdk.NewInProcExecutor(fakeConfigHost{section: section, errMsg: errMsg}, "")
	}

	got := captureStdout(t, func() error {
		return runCleanCLI(context.Background(), execFor(spec.Opaque{}, ""), []string{"--check", "--dry-run"})
	})
	if !strings.Contains(got, "check: would remove 0 run artifact(s) (retention.check_run=0, NOTES.md preserved)") {
		t.Fatalf("no retention: want nothing selected under a disabled count, got:\n%s", got)
	}

	got = captureStdout(t, func() error {
		return runCleanCLI(context.Background(), execFor(spec.Opaque{"retention": map[string]any{"check_run": 1}}, ""), []string{"--check", "--dry-run"})
	})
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

	if err := runCleanCLI(context.Background(), execFor(nil, "section.operations is not a mapping"), []string{"--check", "--dry-run"}); err == nil {
		t.Fatal("an unreadable section must fail the retention category, never prune as if the section set nothing")
	}
	if err := runCleanCLI(context.Background(), nil, []string{"--check", "--dry-run"}); err == nil {
		t.Fatal("no host service must fail the retention category loudly")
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
