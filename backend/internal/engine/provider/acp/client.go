package acp

import (
	"cmp"
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/coder/acp-go-sdk"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
)

// turn is the ACP client for one turn. It maps session updates to domain payloads: message chunks go out live as
// AgentTextDelta and are stored as one AgentText per message; a tool call is stored once it runs, asks for permission,
// or the turn ends, so the updates that fill in its title and input arrive first.
type turn struct {
	ctx    context.Context
	id     string
	emit   func(domain.Payload) error
	permit func(context.Context, domain.PermissionRequested) (string, error)

	mu        sync.Mutex
	replaying bool
	text      strings.Builder
	messageID string
	calls     map[acp.ToolCallId]*call
	order     []acp.ToolCallId
	cost      *acp.Cost
	err       error
}

type call struct {
	title   string
	input   json.RawMessage
	stored  bool
	settled bool
}

func newTurn(ctx context.Context, id string, emit func(domain.Payload) error, permit func(context.Context, domain.PermissionRequested) (string, error)) *turn {
	return &turn{ctx: ctx, id: id, emit: emit, permit: permit, calls: map[acp.ToolCallId]*call{}}
}

var _ acp.Client = (*turn)(nil)

func (t *turn) setReplaying(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.replaying = on
}

func (t *turn) SessionUpdate(_ context.Context, n acp.SessionNotification) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.replaying || t.err != nil {
		return nil
	}

	u := n.Update
	switch {
	case u.AgentMessageChunk != nil:
		t.chunk(u.AgentMessageChunk)
	case u.ToolCall != nil:
		tc := u.ToolCall
		t.flushText()
		c := t.call(tc.ToolCallId)
		c.title, c.input = cmpTitle(tc.Name, tc.Title), tc.RawInput
		t.progress(tc.ToolCallId, tc.Status, tc.Content, tc.RawOutput)
	case u.ToolCallUpdate != nil:
		tu := u.ToolCallUpdate
		c := t.call(tu.ToolCallId)
		t.merge(c, tu.Title, tu.Name, tu.RawInput)
		status, _ := tu.Status.Value()
		content, _ := tu.Content.Value()
		output, _ := tu.RawOutput.Value()
		t.progress(tu.ToolCallId, status, content, output)
	case u.UsageUpdate != nil && u.UsageUpdate.Cost != nil:
		t.cost = u.UsageUpdate.Cost
	case u.Notice != nil:
		t.flushText()
		text := u.Notice.Title
		if d := u.Notice.Description; d != nil && *d != "" {
			text += ": " + *d
		}
		t.store(domain.Notice{TurnID: t.id, Text: text})
	}

	return nil
}

func (t *turn) chunk(m *acp.SessionUpdateAgentMessageChunk) {
	if m.Content.Text == nil {
		return
	}
	if id := messageID(m.MessageId); id != t.messageID {
		t.flushText()
		t.messageID = id
	}
	t.text.WriteString(m.Content.Text.Text)
	t.store(domain.AgentTextDelta{TurnID: t.id, Text: m.Content.Text.Text})
}

func messageID(id *acp.MessageId) string {
	if id == nil {
		return ""
	}

	return string(*id)
}

func (t *turn) flushText() {
	if t.text.Len() > 0 {
		t.store(domain.AgentText{TurnID: t.id, Text: t.text.String()})
		t.text.Reset()
	}
}

func (t *turn) call(id acp.ToolCallId) *call {
	c, ok := t.calls[id]
	if !ok {
		c = &call{}
		t.calls[id] = c
		t.order = append(t.order, id)
	}

	return c
}

func (t *turn) merge(c *call, title, name acp.Patch[string], input acp.Patch[json.RawMessage]) {
	if c.stored {
		return
	}
	if v, ok := name.Value(); ok && v != "" {
		c.title = v
	} else if v, ok := title.Value(); ok && v != "" {
		c.title = v
	}
	if v, ok := input.Value(); ok {
		c.input = v
	}
}

func (t *turn) progress(id acp.ToolCallId, status acp.ToolCallStatus, content []acp.ToolCallContent, output json.RawMessage) {
	switch status {
	case acp.ToolCallStatusInProgress:
		t.storeCall(id)
	case acp.ToolCallStatusCompleted, acp.ToolCallStatusFailed:
		t.storeCall(id)
		c := t.calls[id]
		if c.settled {
			return
		}
		c.settled = true
		t.store(domain.ToolResult{TurnID: t.id, CallID: string(id), Output: toolOutput(content, output), IsError: status == acp.ToolCallStatusFailed})
	}
}

func (t *turn) storeCall(id acp.ToolCallId) {
	c := t.call(id)
	if c.stored {
		return
	}
	c.stored = true
	t.store(domain.ToolCall{TurnID: t.id, CallID: string(id), Name: c.title, Input: c.input})
}

func (t *turn) store(p domain.Payload) {
	if t.err == nil {
		t.err = t.emit(p)
	}
}

func cmpTitle(name *string, title string) string {
	if name != nil && *name != "" {
		return *name
	}

	return title
}

func toolOutput(content []acp.ToolCallContent, raw json.RawMessage) string {
	var parts []string
	for _, c := range content {
		switch {
		case c.Content != nil && c.Content.Content.Text != nil:
			parts = append(parts, c.Content.Content.Text.Text)
		case c.Diff != nil:
			parts = append(parts, "[diff "+c.Diff.Path+"]")
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, "\n")
	}

	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}

	return string(raw)
}

func (t *turn) notice(text string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.store(domain.Notice{TurnID: t.id, Text: text})

	return t.err
}

// finish stores the last message and any tool call that never ran, and reports the first failed emit.
func (t *turn) finish() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.flushText()
	for _, id := range t.order {
		t.storeCall(id)
	}

	return t.err
}

func (t *turn) usage(u *acp.Usage) (domain.Usage, float64) {
	t.mu.Lock()
	defer t.mu.Unlock()

	var cost float64
	if t.cost != nil && t.cost.Currency == "USD" {
		cost = t.cost.Amount
	}
	if u == nil {
		return domain.Usage{}, cost
	}

	return domain.Usage{
		InputTokens:      u.InputTokens,
		OutputTokens:     u.OutputTokens,
		CacheReadTokens:  deref(u.CachedReadTokens),
		CacheWriteTokens: deref(u.CachedWriteTokens),
	}, cost
}

func deref(n *int64) int64 {
	if n == nil {
		return 0
	}

	return *n
}

var cancelled = acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{Cancelled: &acp.RequestPermissionOutcomeCancelled{}}}

// RequestPermission records the request with the agent's own options and waits for the user's answer.
func (t *turn) RequestPermission(_ context.Context, p acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	t.mu.Lock()
	t.flushText()
	c := t.call(p.ToolCall.ToolCallId)
	t.merge(c, p.ToolCall.Title, p.ToolCall.Name, p.ToolCall.RawInput)
	t.storeCall(p.ToolCall.ToolCallId)
	req := domain.PermissionRequested{TurnID: t.id, RequestID: domain.NewID(), CallID: string(p.ToolCall.ToolCallId), Title: c.title}
	for _, o := range p.Options {
		req.Options = append(req.Options, domain.PermissionOption{ID: string(o.OptionId), Name: o.Name, Kind: string(o.Kind)})
	}
	err := t.err
	t.mu.Unlock()

	if err != nil || t.permit == nil {
		return cancelled, nil
	}

	choice, err := t.permit(t.ctx, req)
	if err != nil {
		t.mu.Lock()
		t.err = cmp.Or(t.err, err)
		t.mu.Unlock()
	}
	if err != nil || choice == "" {
		return cancelled, nil
	}

	return acp.RequestPermissionResponse{Outcome: acp.RequestPermissionOutcome{Selected: &acp.RequestPermissionOutcomeSelected{OptionId: acp.PermissionOptionId(choice)}}}, nil
}

var errUnsupported = acp.NewMethodNotFound("hangar offers no client capabilities")

func (t *turn) ReadTextFile(context.Context, acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	return acp.ReadTextFileResponse{}, errUnsupported
}

func (t *turn) WriteTextFile(context.Context, acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	return acp.WriteTextFileResponse{}, errUnsupported
}

func (t *turn) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, errUnsupported
}

func (t *turn) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, errUnsupported
}

func (t *turn) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, errUnsupported
}

func (t *turn) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, errUnsupported
}

func (t *turn) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, errUnsupported
}

func (t *turn) CreateElicitation(context.Context, acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	return acp.CreateElicitationResponse{}, errUnsupported
}

func (t *turn) CompleteElicitation(context.Context, acp.CompleteElicitationNotification) error {
	return nil
}
