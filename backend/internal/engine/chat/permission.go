package chat

import (
	"context"
	"fmt"
	"slices"

	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
)

type permission struct {
	chatID  string
	options []domain.PermissionOption
	answer  chan string
}

// permit records an agent's permission request and waits for RespondToPermission or the end of the turn.
// Only an isolated runtime with auto-approve on answers by itself, and it still records both events.
func (s *Service) permit(c domain.Chat) func(context.Context, domain.PermissionRequested) (string, error) {
	return func(ctx context.Context, r domain.PermissionRequested) (string, error) {
		persist := context.WithoutCancel(ctx)
		resolved := domain.PermissionResolved{TurnID: r.TurnID, RequestID: r.RequestID}

		if i := slices.IndexFunc(r.Options, isAllowOnce); i >= 0 && s.Runtime.Isolated() && c.Agent.AutoApprove {
			if _, err := s.append(persist, c.ID, domain.AuthorAgent, r); err != nil {
				return "", err
			}
			resolved.OptionID, resolved.Auto = r.Options[i].ID, true
			_, err := s.append(persist, c.ID, domain.AuthorAgent, resolved)

			return resolved.OptionID, err
		}

		p := &permission{chatID: c.ID, options: r.Options, answer: make(chan string, 1)}
		s.mu.Lock()
		s.perms[r.RequestID] = p
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.perms, r.RequestID)
			s.mu.Unlock()
		}()
		if _, err := s.append(persist, c.ID, domain.AuthorAgent, r); err != nil {
			return "", err
		}

		author := domain.AuthorAgent
		select {
		case resolved.OptionID = <-p.answer:
			author = s.Store.MemberID()
		case <-ctx.Done():
		}
		_, err := s.append(persist, c.ID, author, resolved)

		return resolved.OptionID, err
	}
}

func isAllowOnce(o domain.PermissionOption) bool { return o.Kind == "allow_once" }

// RespondToPermission answers a pending permission request with one of the options the agent offered.
func (s *Service) RespondToPermission(chatID, requestID, optionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.perms[requestID]
	if !ok || p.chatID != chatID {
		return fmt.Errorf("permission request %s in chat %s is not pending: %w", requestID, chatID, domain.ErrNotFound)
	}
	if !slices.ContainsFunc(p.options, func(o domain.PermissionOption) bool { return o.ID == optionID }) {
		return fmt.Errorf("option %q was not offered: %w", optionID, domain.ErrInvalid)
	}
	delete(s.perms, requestID)
	p.answer <- optionID

	return nil
}
