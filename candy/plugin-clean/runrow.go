package clean

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/opencharly/sdk"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
	"github.com/opencharly/spec/transport"
)

// runrow.go — the `run` row of `subcommand:clean` (DESIGN §4.2, D-PROTO-10): a bidirectional
// terminal stream. Core sends the first frame with #RunInput{config}, where config carries the
// command's parsed args (`{"args": [...]}`); the CLI's stdout and stderr travel back as chunk
// frames and the final exit frame carries the exit status.

// Run answers the `run` row.
func (server) Run(stream pb.Charly_RunServer) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	var in spec.RunInput
	if len(first.GetInputJson()) > 0 {
		if err := json.Unmarshal(first.GetInputJson(), &in); err != nil {
			return fmt.Errorf("clean run: decode #RunInput: %w", err)
		}
	}
	var args []string
	if raw, ok := in.Config["args"]; ok {
		b, _ := json.Marshal(raw)
		if err := json.Unmarshal(b, &args); err != nil {
			return fmt.Errorf("clean run: decode config.args: %w", err)
		}
	}

	ctx := stream.Context()
	var exec *sdk.Executor
	closer := func() {}
	if e, ok := sdk.ExecutorFromContext(ctx); ok {
		exec = e
	} else if client, conn, herr := transport.HostClient(); herr == nil {
		exec = sdk.NewInProcExecutor(client, "")
		closer = func() { _ = conn.Close() }
	}
	defer closer()

	// Capture the CLI's stdout and stderr into the terminal stream.
	var mu sync.Mutex
	send := func(streamName string, p []byte) error {
		mu.Lock()
		defer mu.Unlock()
		arm, _ := json.Marshal(map[string]any{"chunk": map[string]any{
			"stream": streamName,
			"data":   base64.StdEncoding.EncodeToString(p),
		}})
		return stream.Send(&pb.TerminalFrame{StreamJson: arm})
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	r, w, perr := os.Pipe()
	if perr != nil {
		return fmt.Errorf("clean run: capture pipe: %w", perr)
	}
	os.Stdout, os.Stderr = w, w
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		buf := make([]byte, 32*1024)
		for {
			n, rerr := r.Read(buf)
			if n > 0 {
				_ = send("stdout", buf[:n])
			}
			if rerr != nil {
				return
			}
		}
	}()
	runErr := runCleanCLI(ctx, exec, args)
	os.Stdout, os.Stderr = oldOut, oldErr
	_ = w.Close()
	wg.Wait()
	_ = r.Close()

	code := 0
	if runErr != nil {
		code = 1
		_ = send("stderr", []byte(runErr.Error()+"\n"))
	}
	mu.Lock()
	defer mu.Unlock()
	exitArm, _ := json.Marshal(map[string]any{"exit": map[string]any{"exit_status": code}})
	return stream.Send(&pb.TerminalFrame{StreamJson: exitArm})
}
