package acp

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/provider"
)

// The fixtures are real sessions recorded with TestRecord: claude-agent-acp 0.70, and opencode 1.19.6 for opencode-*.
// The recorder drops account notifications and the user's command list.
const recordedSession = "fa41ea54-f1f3-484c-9a99-83c8e69f5393"

type recorded struct {
	payloads []domain.Payload
	res      provider.Result
	err      error
	replay   *replayRuntime
}

func replayTurn(t *testing.T, ctx context.Context, lines []fixtureLine, req provider.Request) recorded {
	t.Helper()
	rt := newReplay(lines)
	var mu sync.Mutex
	var payloads []domain.Payload
	req.TurnID = "turn-1"
	p := Provider{Runtime: rt, Agent: Agents[0]}
	res, err := p.Run(ctx, req, func(pl domain.Payload) error {
		mu.Lock()
		defer mu.Unlock()
		payloads = append(payloads, pl)
		return nil
	})

	return recorded{payloads: payloads, res: res, err: err, replay: rt}
}

func allowOnce(_ context.Context, r domain.PermissionRequested) (string, error) {
	i := slices.IndexFunc(r.Options, func(o domain.PermissionOption) bool { return o.Kind == "allow_once" })
	return r.Options[i].ID, nil
}

// summarize lists stored payloads; deltas are left out because only their sum matters.
func summarize(payloads []domain.Payload) []string {
	var out []string
	for _, p := range payloads {
		switch p := p.(type) {
		case domain.AgentText:
			out = append(out, "agent_text "+p.Text)
		case domain.ToolCall:
			out = append(out, "tool_call "+p.Name)
		case domain.ToolResult:
			out = append(out, "tool_result"+map[bool]string{true: " error"}[p.IsError])
		case domain.PermissionRequested:
			out = append(out, "permission_requested "+p.Title)
		case domain.Notice:
			out = append(out, "notice")
		}
	}

	return out
}

func TestRecordedTurns(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		want    []string
	}{
		{fixture: "text", want: []string{"agent_text hello there"}},
		{fixture: "tools", want: []string{
			"agent_text Let me look.",
			"tool_call Read README.md",
			"tool_result",
			"tool_call ls",
			"tool_result",
			"agent_text The README says this is a demo repository with nothing else in it, and `README.md` is the only file in the directory.",
		}},
		{fixture: "opencode-tools", want: []string{
			"agent_text I'll create the file",
			"tool_call write",
			"tool_result",
			"tool_call ls",
			"tool_result",
			"agent_text done",
		}},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			got := replayTurn(t, t.Context(), readFixture(t, tc.fixture), provider.Request{Prompts: []string{"go"}})
			if got.err != nil {
				t.Fatal(got.err)
			}
			if s := summarize(got.payloads); len(s) != len(tc.want) || !matchPrefixes(s, tc.want) {
				t.Fatalf("payloads = %q, want %q", s, tc.want)
			}
		})
	}
}

func matchPrefixes(got, want []string) bool {
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			return false
		}
	}

	return true
}

func TestEachMessageIsStoredOnceAfterItsDeltas(t *testing.T) {
	got := replayTurn(t, t.Context(), readFixture(t, "tools"), provider.Request{Prompts: []string{"go"}})
	if got.err != nil {
		t.Fatal(got.err)
	}

	var streamed strings.Builder
	texts := 0
	for _, p := range got.payloads {
		switch p := p.(type) {
		case domain.AgentTextDelta:
			streamed.WriteString(p.Text)
		case domain.AgentText:
			texts++
			if streamed.String() != p.Text {
				t.Fatalf("agent_text %q follows deltas %q", p.Text, streamed.String())
			}
			streamed.Reset()
		default:
			if streamed.Len() > 0 {
				t.Fatalf("%s arrived before the message streamed so far was stored", p.EventType())
			}
		}
	}
	if texts != 2 || streamed.Len() > 0 {
		t.Fatalf("stored %d messages with %q left over, want 2 and none", texts, streamed.String())
	}
}

func TestInitializeOffersNoClientCapabilities(t *testing.T) {
	got := replayTurn(t, t.Context(), readFixture(t, "text"), provider.Request{Prompts: []string{"go"}})
	if got.err != nil {
		t.Fatal(got.err)
	}

	var params struct {
		ClientCapabilities struct {
			Fs       map[string]bool `json:"fs"`
			Terminal bool            `json:"terminal"`
		} `json:"clientCapabilities"`
	}
	if err := json.Unmarshal(got.replay.messages("initialize")[0].Params, &params); err != nil {
		t.Fatal(err)
	}
	if c := params.ClientCapabilities; c.Terminal || c.Fs["readTextFile"] || c.Fs["writeTextFile"] {
		t.Fatalf("client capabilities = %+v, want none", c)
	}
}

func TestNewSessionReportsUsageAndCost(t *testing.T) {
	got := replayTurn(t, t.Context(), readFixture(t, "text"), provider.Request{Prompts: []string{"go"}})
	if got.err != nil {
		t.Fatal(got.err)
	}

	want := domain.Usage{InputTokens: 2, OutputTokens: 5, CacheReadTokens: 9335, CacheWriteTokens: 18165}
	if got.res.SessionID != recordedSession || got.res.Usage != want || got.res.CostUSD != 0.1474205 {
		t.Fatalf("result = %+v", got.res)
	}
}

func TestResumeLoadsSessionWithoutReplayingHistory(t *testing.T) {
	got := replayTurn(t, t.Context(), readFixture(t, "text-resume"), provider.Request{SessionID: recordedSession, Prompts: []string{"go"}})
	if got.err != nil {
		t.Fatal(got.err)
	}

	if s := summarize(got.payloads); !reflect.DeepEqual(s, []string{"agent_text hello"}) {
		t.Fatalf("payloads = %q, want only this turn's reply", s)
	}
	if len(got.replay.messages("session/load")) != 1 || len(got.replay.messages("session/new")) != 0 {
		t.Fatal("resume did not use session/load")
	}
	if got.res.SessionID != recordedSession || got.res.CostUSD != 0 {
		t.Fatalf("result = %+v, want the same session and no cumulative cost", got.res)
	}
}

func TestResumeWithoutLoadStartsNewSessionAndSaysSo(t *testing.T) {
	lines := readFixture(t, "text")
	for i, l := range lines {
		lines[i].Msg = bytes.Replace(l.Msg, []byte(`"loadSession":true`), []byte(`"loadSession":false`), 1)
	}

	got := replayTurn(t, t.Context(), lines, provider.Request{SessionID: "old-session", Prompts: []string{"go"}})
	if got.err != nil {
		t.Fatal(got.err)
	}
	if s := summarize(got.payloads); !reflect.DeepEqual(s, []string{"notice", "agent_text hello there"}) {
		t.Fatalf("payloads = %q", s)
	}
	if got.res.SessionID != recordedSession {
		t.Fatalf("session = %q, want the new one", got.res.SessionID)
	}
}

func TestPermissionOffersTheAgentsOptionsAndAnswers(t *testing.T) {
	for _, tc := range []struct{ fixture, mode, tool, option string }{
		{fixture: "permission", mode: "default", tool: "Write", option: "allow-once"},
		{fixture: "opencode-permission", tool: "write", option: "once"},
	} {
		t.Run(tc.fixture, func(t *testing.T) { testPermission(t, tc.fixture, tc.mode, tc.tool, tc.option) })
	}
}

func testPermission(t *testing.T, fixture, mode, tool, option string) {
	lines := readFixture(t, fixture)
	var asked []domain.PermissionRequested
	got := replayTurn(t, t.Context(), lines, provider.Request{
		Mode:    mode,
		Prompts: []string{"go"},
		Permit: func(ctx context.Context, r domain.PermissionRequested) (string, error) {
			asked = append(asked, r)
			return allowOnce(ctx, r)
		},
	})
	if got.err != nil {
		t.Fatal(got.err)
	}

	var sent struct {
		Options []struct {
			OptionID string `json:"optionId"`
		} `json:"options"`
	}
	request := agentRequest(t, lines, "session/request_permission")
	if err := json.Unmarshal(request.Params, &sent); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || len(asked[0].Options) != len(sent.Options) {
		t.Fatalf("asked %+v, want one request with the agent's %d options", asked, len(sent.Options))
	}
	for i, o := range sent.Options {
		if asked[0].Options[i].ID != o.OptionID {
			t.Fatalf("option %d = %q, want the agent's %q", i, asked[0].Options[i].ID, o.OptionID)
		}
	}
	if s := summarize(got.payloads); len(s) != 3 || s[0] != "tool_call "+tool || s[2] != "agent_text done" {
		t.Fatalf("payloads = %q", s)
	}

	answer, _ := got.replay.response(request.ID)
	if !bytes.Contains(answer.Result, []byte(`"optionId":"`+option+`"`)) {
		t.Fatalf("answer = %s, want %s selected", answer.Result, option)
	}
}

func TestInterruptWhilePermissionPendingCancels(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	lines := readFixture(t, "interrupt-permission")
	got := replayTurn(t, ctx, lines, provider.Request{
		Mode:    "default",
		Prompts: []string{"go"},
		Permit: func(ctx context.Context, _ domain.PermissionRequested) (string, error) {
			cancel()
			<-ctx.Done()
			return "", nil
		},
	})
	if got.err != nil {
		t.Fatal(got.err)
	}

	answer, _ := got.replay.response(agentRequest(t, lines, "session/request_permission").ID)
	if !bytes.Contains(answer.Result, []byte(`"outcome":"cancelled"`)) {
		t.Fatalf("answer = %s, want cancelled", answer.Result)
	}
	if len(got.replay.messages("session/cancel")) != 1 {
		t.Fatal("interrupt did not send session/cancel")
	}
}

func TestCancelKillsAnAgentThatKeepsRunning(t *testing.T) {
	lines := readFixture(t, "text")
	prompt := slices.IndexFunc(lines, func(l fixtureLine) bool { return bytes.Contains(l.Msg, []byte(`"session/prompt"`)) })
	rt := newReplay(lines[:prompt+1])

	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-rt.prompted
		cancel()
	}()
	p := Provider{Runtime: rt, Agent: Agents[0], CancelGrace: time.Millisecond}
	if _, err := p.Run(ctx, provider.Request{TurnID: "turn-1", Prompts: []string{"go"}}, func(domain.Payload) error { return nil }); err == nil {
		t.Fatal("a killed turn reported no error")
	}

	if len(rt.messages("session/cancel")) != 1 || !rt.proc.wasKilled() {
		t.Fatal("cancel did not ask the agent to stop before killing it")
	}
}

func agentRequest(t *testing.T, lines []fixtureLine, method string) rpcMessage {
	t.Helper()
	for _, l := range lines {
		var m rpcMessage
		if err := json.Unmarshal(l.Msg, &m); err != nil {
			t.Fatal(err)
		}
		if l.Dir == "out" && m.Method == method {
			return m
		}
	}
	t.Fatalf("fixture has no %s", method)

	return rpcMessage{}
}
