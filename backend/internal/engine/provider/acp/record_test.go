package acp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/gittest"
	"github.com/dnlaglr/openhangar/backend/internal/engine/provider"
	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox"
	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox/worktree"
)

// TestRecord records a real session into testdata. It runs only when asked, for example:
//
//	HANGAR_ACP_RECORD=claude-acp HANGAR_ACP_FIXTURE=text HANGAR_ACP_PROMPT='Say hello' go test -run TestRecord ./internal/engine/provider/acp
//
// HANGAR_ACP_MODE sets the session mode, for example default to make Claude ask before it edits.
// HANGAR_ACP_PERMIT picks the answer to permission requests: allow (default), reject or interrupt.
// HANGAR_ACP_SEED_FILE and HANGAR_ACP_SEED_CONTENT add a file to the repository, such as an agent config that asks for permission.
// HANGAR_ACP_PROMPT2 records a second turn that resumes the session into <fixture>-resume.
func TestRecord(t *testing.T) {
	name := os.Getenv("HANGAR_ACP_RECORD")
	if name == "" {
		t.Skip("set HANGAR_ACP_RECORD to an agent name to record a fixture")
	}
	i := slices.IndexFunc(Agents, func(a Agent) bool { return a.Name == name })
	if i < 0 {
		t.Fatalf("unknown agent %q", name)
	}

	root := t.TempDir()
	dir := filepath.Join(root, "ws")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# demo\n\nA demo repository.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if f := os.Getenv("HANGAR_ACP_SEED_FILE"); f != "" {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(os.Getenv("HANGAR_ACP_SEED_CONTENT")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gittest.Must(t, dir, "init", "--quiet")
	gittest.Must(t, dir, "add", ".")
	gittest.Must(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "-m", "init")

	fixture := os.Getenv("HANGAR_ACP_FIXTURE")
	mode := os.Getenv("HANGAR_ACP_MODE")
	res := record(t, Agents[i], root, fixture, provider.Request{Spec: sandbox.Spec{WorkspaceID: "ws"}, TurnID: "turn-1", Mode: mode, Prompts: []string{os.Getenv("HANGAR_ACP_PROMPT")}})
	if p := os.Getenv("HANGAR_ACP_PROMPT2"); p != "" {
		record(t, Agents[i], root, fixture+"-resume", provider.Request{Spec: sandbox.Spec{WorkspaceID: "ws"}, TurnID: "turn-2", SessionID: res.SessionID, Mode: mode, Prompts: []string{p}})
	}
}

func record(t *testing.T, a Agent, root, fixture string, req provider.Request) provider.Result {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	req.Permit = func(ctx context.Context, r domain.PermissionRequested) (string, error) {
		t.Logf("permission: %+v", r)
		kind := map[string]string{"": "allow_once", "allow": "allow_once", "reject": "reject_once"}[os.Getenv("HANGAR_ACP_PERMIT")]
		if i := slices.IndexFunc(r.Options, func(o domain.PermissionOption) bool { return o.Kind == kind }); kind != "" && i >= 0 {
			return r.Options[i].ID, nil
		}
		cancel()
		<-ctx.Done()

		return "", nil
	}

	rec := &recorder{}
	p := Provider{Runtime: recordingRuntime{Runtime: worktree.Runtime{Root: root}, rec: rec}, Agent: a}
	res, err := p.Run(ctx, req, func(pl domain.Payload) error {
		if _, ok := pl.(domain.AgentTextDelta); !ok {
			t.Logf("%s %+v", pl.EventType(), pl)
		}
		return nil
	})
	t.Logf("result %+v, err %v", res, err)

	out := scrub(rec.buf.String(), root)
	if err := os.WriteFile(filepath.Join("testdata", fixture+".jsonl"), []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}

	return res
}

type recordingRuntime struct {
	sandbox.Runtime
	rec *recorder
}

func (r recordingRuntime) Exec(ctx context.Context, spec sandbox.Spec, cmd sandbox.Cmd) (sandbox.Process, error) {
	p, err := r.Runtime.Exec(ctx, spec, cmd)
	if err != nil || cmd.Name == "pwd" {
		return p, err
	}

	return recordingProcess{Process: p, in: &lineTagger{rec: r.rec, dir: "in", w: p.Stdin()}, out: io.TeeReader(p.Stdout(), &lineTagger{rec: r.rec, dir: "out", w: io.Discard})}, nil
}

type recordingProcess struct {
	sandbox.Process
	in  *lineTagger
	out io.Reader
}

func (p recordingProcess) Stdin() io.WriteCloser { return p.in }
func (p recordingProcess) Stdout() io.Reader     { return p.out }

type recorder struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

type lineTagger struct {
	rec     *recorder
	dir     string
	w       io.Writer
	partial []byte
}

func (l *lineTagger) Write(b []byte) (int, error) {
	l.partial = append(l.partial, b...)
	for {
		i := bytes.IndexByte(l.partial, '\n')
		if i < 0 {
			break
		}
		line := bytes.TrimSpace(l.partial[:i])
		l.partial = l.partial[i+1:]
		if len(line) == 0 {
			continue
		}
		tagged, err := json.Marshal(fixtureLine{Dir: l.dir, Msg: line})
		if err != nil {
			return 0, err
		}
		l.rec.mu.Lock()
		l.rec.buf.Write(append(tagged, '\n'))
		l.rec.mu.Unlock()
	}

	return l.w.Write(b)
}

func (l *lineTagger) Close() error {
	if c, ok := l.w.(io.Closer); ok {
		return c.Close()
	}

	return nil
}

var (
	email = regexp.MustCompile(`[\w.+-]+@[\w-]+(\.[\w-]+)+`)
	// noise is account status and the user's own command list: private, and nothing the provider maps.
	noise = []string{`"method":"_auth/status_update"`, `"method":"auth/status_update"`, `"sessionUpdate":"available_commands_update"`}
)

func scrub(recorded, root string) string {
	var kept []string
	for _, line := range strings.SplitAfter(recorded, "\n") {
		if !slices.ContainsFunc(noise, func(n string) bool { return strings.Contains(line, n) }) {
			kept = append(kept, line)
		}
	}

	return email.ReplaceAllString(strings.ReplaceAll(strings.Join(kept, ""), root, "/work"), "user@example.com")
}
