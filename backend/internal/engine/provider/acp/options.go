package acp

import (
	"context"
	"fmt"

	"github.com/coder/acp-go-sdk"

	"github.com/dnlaglr/openhangar/backend/internal/engine/provider"
)

type Choice struct {
	ID   string
	Name string
}

// Options are the models, modes and efforts a session offers.
type Options struct {
	Models  []Choice
	Modes   []Choice
	Efforts []Choice
}

// sessionOptions remembers which config option or legacy mode list backs each choice, to apply a chat's picks.
type sessionOptions struct {
	Options
	model, mode, effort acp.SessionConfigId
	legacyModes         bool
}

func newSessionOptions(config []acp.SessionConfigOption, modes *acp.SessionModeState) sessionOptions {
	var o sessionOptions
	for _, c := range config {
		s := c.Select
		if s == nil || s.Category == nil {
			continue
		}
		choices := selectChoices(s.Options)
		switch *s.Category {
		case acp.SessionConfigOptionCategoryModel:
			o.model, o.Models = s.Id, choices
		case acp.SessionConfigOptionCategoryMode:
			o.mode, o.Modes = s.Id, choices
		case acp.SessionConfigOptionCategoryThoughtLevel:
			o.effort, o.Efforts = s.Id, choices
		}
	}
	if o.mode == "" && modes != nil {
		o.legacyModes = true
		for _, m := range modes.AvailableModes {
			o.Modes = append(o.Modes, Choice{ID: string(m.Id), Name: m.Name})
		}
	}

	return o
}

func selectChoices(opts acp.SessionConfigSelectOptions) []Choice {
	var all []acp.SessionConfigSelectOption
	if opts.Ungrouped != nil {
		all = *opts.Ungrouped
	}
	if opts.Grouped != nil {
		for _, g := range *opts.Grouped {
			all = append(all, g.Options...)
		}
	}

	choices := make([]Choice, len(all))
	for i, c := range all {
		choices[i] = Choice{ID: string(c.Value), Name: c.Name}
	}

	return choices
}

// apply sets the chat's model, mode and effort. A pick the session does not offer fails the turn instead of being ignored.
func (o sessionOptions) apply(ctx context.Context, conn *acp.ClientSideConnection, id acp.SessionId, req provider.Request) error {
	for _, pick := range []struct {
		what, value string
		config      acp.SessionConfigId
	}{
		{"model", req.Model, o.model},
		{"mode", req.Mode, o.mode},
		{"effort", req.Effort, o.effort},
	} {
		if pick.value == "" {
			continue
		}
		var err error
		switch {
		case pick.config != "":
			_, err = conn.SetSessionConfigOption(ctx, acp.SetSessionConfigOptionRequest{ValueId: &acp.SetSessionConfigOptionValueId{
				SessionId: id, ConfigId: pick.config, Value: acp.SessionConfigValueId(pick.value),
			}})
		case pick.what == "mode" && o.legacyModes:
			_, err = conn.SetSessionMode(ctx, acp.SetSessionModeRequest{SessionId: id, ModeId: acp.SessionModeId(pick.value)})
		default:
			err = fmt.Errorf("the agent offers no %s choice", pick.what)
		}
		if err != nil {
			return fmt.Errorf("set %s %q: %w", pick.what, pick.value, err)
		}
	}

	return nil
}
