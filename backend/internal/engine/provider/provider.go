package provider

import (
	"context"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox"
)

type Request struct {
	Spec      sandbox.Spec
	TurnID    string
	SessionID string
	Prompts   []string
	Model     string
	Effort    string
	Mode      string
	// Permit records the agent's permission request and blocks until it is answered. It returns the chosen option,
	// or "" when ctx ends first, which the provider reports to the agent as cancelled.
	Permit func(ctx context.Context, r domain.PermissionRequested) (optionID string, err error)
}

type Result struct {
	SessionID  string
	DurationMS int64
	Usage      domain.Usage
	CostUSD    float64
}

// Provider runs one turn of an agent. Cancelling ctx interrupts the turn; Run returns once the agent has stopped.
// emit stores each payload, except AgentTextDelta, which only reaches live subscribers.
type Provider interface {
	Run(ctx context.Context, req Request, emit func(domain.Payload) error) (Result, error)
}
