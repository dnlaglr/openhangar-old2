package acp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/coder/acp-go-sdk"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/provider"
	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox"
)

const (
	cancelGrace = 10 * time.Second
	exitGrace   = 5 * time.Second
)

type Provider struct {
	Runtime sandbox.Runtime
	Agent   Agent
	// Raw receives every line the agent writes, for debugging and recording fixtures.
	Raw io.Writer
	// CancelGrace is how long the agent gets to stop after session/cancel before it is killed; zero means cancelGrace.
	CancelGrace time.Duration
}

var _ provider.Provider = Provider{}

func (p Provider) Run(ctx context.Context, req provider.Request, emit func(domain.Payload) error) (provider.Result, error) {
	cwd, err := sandbox.Output(ctx, p.Runtime, req.Spec, sandbox.Cmd{Name: "pwd"})
	if err != nil {
		return provider.Result{}, fmt.Errorf("find agent cwd: %w", err)
	}
	proc, err := p.Runtime.Exec(context.WithoutCancel(ctx), req.Spec, sandbox.Cmd{Name: p.Agent.Command, Args: p.Agent.Args})
	if err != nil {
		return provider.Result{}, err
	}

	raw := p.Raw
	if raw == nil {
		raw = io.Discard
	}
	t := newTurn(ctx, req.TurnID, emit, req.Permit)
	conn := acp.NewClientSideConnection(t, proc.Stdin(), io.TeeReader(proc.Stdout(), &lineWriter{w: raw}))

	var session atomic.Pointer[acp.SessionId]
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		p.interruptOnCancel(ctx, conn, &session, proc, done)
	}()

	start := time.Now()
	res, err := p.turn(context.WithoutCancel(ctx), conn, t, cwd, req, &session)
	res.DurationMS = time.Since(start).Milliseconds()
	close(done)
	<-stopped

	return res, errors.Join(err, proc.Stdin().Close(), waitOrKill(proc))
}

// lineWriter hands whole lines to w, so the log redactor never sees a secret split across reads. It drops write errors:
// a failing debug log must not break the agent stream.
type lineWriter struct {
	w   io.Writer
	buf []byte
}

func (l *lineWriter) Write(p []byte) (int, error) {
	l.buf = append(l.buf, p...)
	if i := bytes.LastIndexByte(l.buf, '\n'); i >= 0 {
		_, _ = l.w.Write(l.buf[:i+1])
		l.buf = append(l.buf[:0], l.buf[i+1:]...)
	}

	return len(p), nil
}

func (p Provider) turn(ctx context.Context, conn *acp.ClientSideConnection, t *turn, cwd string, req provider.Request, session *atomic.Pointer[acp.SessionId]) (provider.Result, error) {
	init, err := conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientInfo:      &acp.Implementation{Name: "hangar", Version: "0"},
	})
	if err != nil {
		return provider.Result{}, fmt.Errorf("initialize %s: %w", p.Agent.Name, err)
	}

	id, opts, err := openSession(ctx, conn, t, init.AgentCapabilities.LoadSession, cwd, req.SessionID)
	if err != nil {
		return provider.Result{}, err
	}
	session.Store(&id)
	res := provider.Result{SessionID: string(id)}
	if err := opts.apply(ctx, conn, id, req); err != nil {
		return res, err
	}

	prompt := make([]acp.ContentBlock, len(req.Prompts))
	for i, text := range req.Prompts {
		prompt[i] = acp.TextBlock(text)
	}
	resp, err := conn.Prompt(ctx, acp.PromptRequest{SessionId: id, Prompt: prompt})
	if err := t.finish(); err != nil {
		return res, err
	}
	if err != nil {
		return res, fmt.Errorf("prompt: %w", err)
	}

	res.Usage, res.CostUSD = t.usage(resp.Usage)
	if string(id) == req.SessionID {
		// TODO: ACP reports the session's cumulative cost, and a loaded session does not replay the earlier total, so a
		// resumed turn's own cost is unknown until the chat keeps the previous total.
		res.CostUSD = 0
	}
	switch resp.StopReason {
	case acp.StopReasonEndTurn, acp.StopReasonCancelled:
		return res, nil
	default:
		return res, fmt.Errorf("agent stopped: %s", resp.StopReason)
	}
}

// openSession resumes the chat's session when the agent can load it, and otherwise starts a new one and says so.
func openSession(ctx context.Context, conn *acp.ClientSideConnection, t *turn, canLoad bool, cwd, sessionID string) (acp.SessionId, sessionOptions, error) {
	if sessionID != "" && canLoad {
		t.setReplaying(true)
		resp, err := conn.LoadSession(ctx, acp.LoadSessionRequest{SessionId: acp.SessionId(sessionID), Cwd: cwd, McpServers: []acp.McpServer{}})
		t.setReplaying(false)
		if err == nil {
			return acp.SessionId(sessionID), newSessionOptions(resp.ConfigOptions, resp.Modes), nil
		}
		if err := t.notice(fmt.Sprintf("Could not resume the previous session (%v), so this turn starts a new one.", err)); err != nil {
			return "", sessionOptions{}, err
		}
	} else if sessionID != "" {
		if err := t.notice("This agent cannot resume sessions, so this turn starts a new one without the earlier conversation."); err != nil {
			return "", sessionOptions{}, err
		}
	}

	resp, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	if err != nil {
		return "", sessionOptions{}, fmt.Errorf("new session: %w", err)
	}

	return resp.SessionId, newSessionOptions(resp.ConfigOptions, resp.Modes), nil
}

// interruptOnCancel asks the agent to stop so the session stays resumable, and kills it if it doesn't stop in time.
func (p Provider) interruptOnCancel(ctx context.Context, conn *acp.ClientSideConnection, session *atomic.Pointer[acp.SessionId], proc sandbox.Process, done <-chan struct{}) {
	select {
	case <-done:
		return
	case <-ctx.Done():
	}

	id := session.Load()
	if id == nil || conn.Cancel(context.WithoutCancel(ctx), acp.CancelNotification{SessionId: *id}) != nil {
		_ = proc.Kill()

		return
	}

	grace := p.CancelGrace
	if grace == 0 {
		grace = cancelGrace
	}
	select {
	case <-done:
	case <-time.After(grace):
		_ = proc.Kill()
	}
}

// waitOrKill gives the agent exitGrace to exit after its input closes, so nothing it started outlives the turn.
func waitOrKill(proc sandbox.Process) error {
	exited := make(chan error, 1)
	go func() { exited <- proc.Wait() }()

	select {
	case err := <-exited:
		return err
	case <-time.After(exitGrace):
		_ = proc.Kill()

		return <-exited
	}
}
