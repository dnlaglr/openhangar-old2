package acp

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox"
)

// A fixture is one recorded agent session, one JSON-RPC message per line, tagged with its direction:
// "out" is what the agent wrote and "in" is what the client sent it.
type fixtureLine struct {
	Dir string          `json:"dir"`
	Msg json.RawMessage `json:"msg"`
}

type rpcMessage struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
}

func (m rpcMessage) isRequest() bool { return m.Method != "" && len(m.ID) > 0 }

func readFixture(t *testing.T, name string) []fixtureLine {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}

	var lines []fixtureLine
	for _, raw := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		var l fixtureLine
		if err := json.Unmarshal(raw, &l); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, l)
	}

	return lines
}

// replayRuntime plays a fixture as the agent. Each recorded client message is awaited before the agent's next lines,
// and recorded request IDs are mapped to the live client's, so the provider runs exactly as it did against the agent.
type replayRuntime struct {
	lines []fixtureLine

	mu       sync.Mutex
	received []rpcMessage
	proc     *replayProcess
	// prompted is closed when the client sends session/prompt.
	prompted chan struct{}
}

func newReplay(lines []fixtureLine) *replayRuntime {
	return &replayRuntime{lines: lines, prompted: make(chan struct{})}
}

func (r *replayRuntime) Create(context.Context, sandbox.Spec) error  { return nil }
func (r *replayRuntime) Destroy(context.Context, sandbox.Spec) error { return nil }
func (r *replayRuntime) Isolated() bool                              { return false }

func (r *replayRuntime) Exec(_ context.Context, _ sandbox.Spec, cmd sandbox.Cmd) (sandbox.Process, error) {
	p := newReplayProcess()
	if cmd.Name == "pwd" {
		go func() {
			_, _ = io.WriteString(p.stdoutW, "/work\n")
			p.exit(p.stdoutW.Close())
		}()

		return p, nil
	}

	r.mu.Lock()
	r.proc = p
	r.mu.Unlock()
	go func() { p.exit(r.play(p)) }()

	return p, nil
}

func (r *replayRuntime) messages(method string) []rpcMessage {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []rpcMessage
	for _, m := range r.received {
		if m.Method == method {
			out = append(out, m)
		}
	}

	return out
}

func (r *replayRuntime) response(id json.RawMessage) (rpcMessage, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.received {
		if m.Method == "" && bytes.Equal(m.ID, id) {
			return m, true
		}
	}

	return rpcMessage{}, false
}

func (r *replayRuntime) play(p *replayProcess) error {
	in := bufio.NewScanner(p.stdinR)
	in.Buffer(nil, 16<<20)
	var unmatched []rpcMessage
	next := func(match func(rpcMessage) bool) (rpcMessage, error) {
		for i, m := range unmatched {
			if match(m) {
				unmatched = append(unmatched[:i], unmatched[i+1:]...)
				return m, nil
			}
		}
		for in.Scan() {
			var m rpcMessage
			if err := json.Unmarshal(in.Bytes(), &m); err != nil {
				return m, err
			}
			r.mu.Lock()
			r.received = append(r.received, m)
			r.mu.Unlock()
			if m.Method == "session/prompt" {
				close(r.prompted)
			}
			if match(m) {
				return m, nil
			}
			unmatched = append(unmatched, m)
		}

		return rpcMessage{}, cmp.Or(in.Err(), io.ErrUnexpectedEOF)
	}

	ids := map[string]json.RawMessage{}
	for _, l := range r.lines {
		var rec rpcMessage
		if err := json.Unmarshal(l.Msg, &rec); err != nil {
			return err
		}

		if l.Dir == "in" {
			live, err := next(func(m rpcMessage) bool {
				if rec.Method == "" {
					return m.Method == "" && bytes.Equal(m.ID, rec.ID)
				}
				return m.Method == rec.Method && m.isRequest() == rec.isRequest()
			})
			if err != nil {
				return fmt.Errorf("waiting for client %s: %w", cmp.Or(rec.Method, "response "+string(rec.ID)), err)
			}
			if rec.isRequest() {
				ids[string(rec.ID)] = live.ID
			}
			continue
		}

		msg := l.Msg
		if rec.Method == "" {
			var err error
			if msg, err = withID(msg, ids[string(rec.ID)]); err != nil {
				return err
			}
		}
		if _, err := p.stdoutW.Write(append(msg, '\n')); err != nil {
			return err
		}
	}

	_, _ = next(func(rpcMessage) bool { return false })

	return p.stdoutW.Close()
}

func withID(msg, id json.RawMessage) (json.RawMessage, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(msg, &m); err != nil {
		return nil, err
	}
	m["id"] = id

	return json.Marshal(m)
}

type replayProcess struct {
	stdinR  *io.PipeReader
	stdinW  *io.PipeWriter
	stdoutR *io.PipeReader
	stdoutW *io.PipeWriter

	once   sync.Once
	done   chan struct{}
	err    error
	killMu sync.Mutex
	killed bool
}

func newReplayProcess() *replayProcess {
	p := &replayProcess{done: make(chan struct{})}
	p.stdinR, p.stdinW = io.Pipe()
	p.stdoutR, p.stdoutW = io.Pipe()

	return p
}

func (p *replayProcess) Stdin() io.WriteCloser { return p.stdinW }
func (p *replayProcess) Stdout() io.Reader     { return p.stdoutR }

func (p *replayProcess) exit(err error) {
	p.once.Do(func() {
		p.err = err
		close(p.done)
	})
}

func (p *replayProcess) Wait() error {
	<-p.done
	return p.err
}

func (p *replayProcess) Kill() error {
	p.killMu.Lock()
	p.killed = true
	p.killMu.Unlock()
	_ = p.stdinR.CloseWithError(errors.New("killed"))
	_ = p.stdoutW.CloseWithError(errors.New("killed"))

	return nil
}

func (p *replayProcess) wasKilled() bool {
	p.killMu.Lock()
	defer p.killMu.Unlock()
	return p.killed
}
