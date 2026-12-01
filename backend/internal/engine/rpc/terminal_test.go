package rpc

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/dnlaglr/openhangar/backend/gen/hangar/v1"
)

func (e env) writeConfig(t *testing.T, config string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(e.dir, ".hangar"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.dir, ".hangar", "config.json"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
}

// attach reads the terminal's stream to its end and returns the first message's data, all data and the exit code.
func (e env) attach(t *testing.T, id string) (replay, all string, code int32) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	stream, err := e.terminals.AttachTerminal(ctx, connect.NewRequest(&v1.AttachTerminalRequest{TerminalId: id}))
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	first := true
	for stream.Receive() {
		m := stream.Msg()
		if first {
			replay, first = string(m.GetData()), false
		}
		all += string(m.GetData())
		if m.ExitCode != nil {
			return replay, all, m.GetExitCode()
		}
	}
	t.Fatalf("stream ended without an exit code: %v; output %q", stream.Err(), all)

	return "", "", 0
}

func TestAttachReplaysRecentOutputThenExitCode(t *testing.T) {
	e := newEnv(t, nil)
	e.writeConfig(t, `{"presets": {"hello": "echo port=$HANGAR_PORT; exit 3"}}`)

	res, err := e.terminals.CreateTerminal(t.Context(), connect.NewRequest(&v1.CreateTerminalRequest{
		WorkspaceId: e.ws.GetId(), Cols: 80, Rows: 24, Preset: "hello",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if name := res.Msg.GetTerminal().GetName(); name != "hello" {
		t.Fatalf("terminal name = %q, want the preset's", name)
	}

	_, all, code := e.attach(t, res.Msg.GetTerminal().GetId())
	if !strings.Contains(all, "port=40000") || code != 3 {
		t.Fatalf("first viewer got %q, exit %d; want port=40000 and exit 3", all, code)
	}

	replay, _, code := e.attach(t, res.Msg.GetTerminal().GetId())
	if !strings.Contains(replay, "port=40000") || code != 3 {
		t.Fatalf("a later viewer's replay is %q, exit %d; want the earlier output and exit 3", replay, code)
	}
}

func TestTerminalSizeMustBeWithinLimits(t *testing.T) {
	e := newEnv(t, nil)
	for _, size := range [][2]uint32{{0, 24}, {80, 1001}} {
		_, err := e.terminals.CreateTerminal(t.Context(), connect.NewRequest(&v1.CreateTerminalRequest{
			WorkspaceId: e.ws.GetId(), Cols: size[0], Rows: size[1],
		}))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("size %v: err = %v, want InvalidArgument", size, err)
		}
	}
}
