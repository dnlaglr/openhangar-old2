package chat

import (
	"context"
	"errors"
	"testing"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/provider"
	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox"
)

var testOptions = []domain.PermissionOption{
	{ID: "allow", Name: "Allow", Kind: "allow_once"},
	{ID: "reject", Name: "Reject", Kind: "reject_once"},
}

// permitTurn asks for permission once and reports the answer the provider got.
func permitTurn(answers chan<- string) turnFunc {
	return func(ctx context.Context, req provider.Request, _ func(domain.Payload) error) (provider.Result, error) {
		choice, err := req.Permit(ctx, domain.PermissionRequested{TurnID: req.TurnID, RequestID: "req-1", Title: "Run ls", Options: testOptions})
		answers <- choice

		return provider.Result{}, err
	}
}

func waitFor(t *testing.T, events <-chan domain.Event, typ string) domain.Event {
	t.Helper()
	for e := range events {
		if e.Type == typ {
			return e
		}
	}
	t.Fatalf("subscription closed before %s", typ)

	return domain.Event{}
}

func (e env) subscribe(t *testing.T) <-chan domain.Event {
	t.Helper()
	sub, err := e.svc.Subscribe(t.Context(), e.chat.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sub.Close)

	return sub.Events
}

func TestPermissionWaitsForResponse(t *testing.T) {
	answers := make(chan string, 1)
	e := newEnv(t, permitTurn(answers))
	events := e.subscribe(t)

	e.post(t, e.chat.ID, "List files")
	requested := decode[domain.PermissionRequested](t, waitFor(t, events, domain.EventPermissionRequested))
	if len(requested.Options) != 2 || requested.Title != "Run ls" {
		t.Fatalf("permission_requested = %+v", requested)
	}

	if err := e.svc.RespondToPermission(e.chat.ID, "req-1", "always"); !errors.Is(err, domain.ErrInvalid) {
		t.Fatalf("respond with an option the agent did not offer: err = %v, want ErrInvalid", err)
	}
	if err := e.svc.RespondToPermission(e.chat.ID, "req-1", "allow"); err != nil {
		t.Fatal(err)
	}
	if got := <-answers; got != "allow" {
		t.Fatalf("provider got %q, want allow", got)
	}
	e.svc.wg.Wait()

	resolved := e.events(t, e.chat.ID, domain.EventPermissionResolved)
	if len(resolved) != 1 || resolved[0].Author != e.svc.Store.MemberID() {
		t.Fatalf("permission_resolved events = %+v, want one by the member", resolved)
	}
	if p := decode[domain.PermissionResolved](t, resolved[0]); p.OptionID != "allow" || p.Auto {
		t.Fatalf("permission_resolved = %+v", p)
	}
	if err := e.svc.RespondToPermission(e.chat.ID, "req-1", "allow"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second response: err = %v, want ErrNotFound", err)
	}
}

func TestInterruptCancelsPendingPermission(t *testing.T) {
	answers := make(chan string, 1)
	e := newEnv(t, permitTurn(answers))
	events := e.subscribe(t)

	e.post(t, e.chat.ID, "List files")
	waitFor(t, events, domain.EventPermissionRequested)
	if !e.svc.Interrupt(e.chat.ID) {
		t.Fatal("no running turn to interrupt")
	}
	if got := <-answers; got != "" {
		t.Fatalf("provider got %q, want a cancelled request", got)
	}
	e.svc.wg.Wait()

	resolved := decode[domain.PermissionResolved](t, e.events(t, e.chat.ID, domain.EventPermissionResolved)[0])
	if resolved.OptionID != "" {
		t.Fatalf("permission_resolved = %+v, want cancelled", resolved)
	}
	if ended := decode[domain.TurnEnded](t, e.events(t, e.chat.ID, domain.EventTurnEnded)[0]); ended.Outcome != domain.OutcomeInterrupted {
		t.Fatalf("turn_ended = %+v, want interrupted", ended)
	}
}

type isolated struct{ sandbox.Runtime }

func (isolated) Isolated() bool { return true }

func TestAutoApproveOnlyInIsolatedRuntime(t *testing.T) {
	answers := make(chan string, 1)
	e := newEnv(t, permitTurn(answers))
	e.svc.Runtime = isolated{e.svc.Runtime}
	c, err := e.svc.Create(t.Context(), e.ws.ID, "Auto", domain.Agent{Provider: "fake", AutoApprove: true})
	if err != nil {
		t.Fatal(err)
	}

	e.post(t, c.ID, "List files")
	if got := <-answers; got != "allow" {
		t.Fatalf("provider got %q, want the allow_once option", got)
	}
	e.svc.wg.Wait()

	if n := len(e.events(t, c.ID, domain.EventPermissionRequested)); n != 1 {
		t.Fatalf("permission_requested events = %d, want 1", n)
	}
	if p := decode[domain.PermissionResolved](t, e.events(t, c.ID, domain.EventPermissionResolved)[0]); p.OptionID != "allow" || !p.Auto {
		t.Fatalf("permission_resolved = %+v, want auto allow", p)
	}
}

func TestTextDeltasReachSubscribersButAreNotStored(t *testing.T) {
	e := newEnv(t, func(_ context.Context, req provider.Request, emit func(domain.Payload) error) (provider.Result, error) {
		if err := emit(domain.AgentTextDelta{TurnID: req.TurnID, Text: "hel"}); err != nil {
			return provider.Result{}, err
		}

		return provider.Result{}, emit(domain.AgentText{TurnID: req.TurnID, Text: "hello"})
	})
	events := e.subscribe(t)

	e.post(t, e.chat.ID, "Say hello")
	delta := waitFor(t, events, domain.EventAgentTextDelta)
	if delta.ID != "" || decode[domain.AgentTextDelta](t, delta).Text != "hel" {
		t.Fatalf("delta = %+v, want an unstored event with the chunk", delta)
	}
	waitFor(t, events, domain.EventAgentText)
	e.svc.wg.Wait()

	if n := len(e.events(t, e.chat.ID, domain.EventAgentTextDelta)); n != 0 {
		t.Fatalf("stored %d deltas, want none", n)
	}
}
