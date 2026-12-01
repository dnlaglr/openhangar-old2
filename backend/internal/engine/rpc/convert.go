package rpc

import (
	"encoding/json"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/dnlaglr/openhangar/backend/gen/hangar/v1"
	"github.com/dnlaglr/openhangar/backend/internal/engine/domain"
	"github.com/dnlaglr/openhangar/backend/internal/engine/git"
	"github.com/dnlaglr/openhangar/backend/internal/engine/provider/acp"
	"github.com/dnlaglr/openhangar/backend/internal/engine/ship"
)

var (
	mergeModes = map[domain.MergeMode]v1.MergeMode{
		domain.MergePR:    v1.MergeMode_MERGE_MODE_PR,
		domain.MergeLocal: v1.MergeMode_MERGE_MODE_LOCAL,
	}
	workspaceStatuses = map[domain.WorkspaceStatus]v1.WorkspaceStatus{
		domain.WorkspaceCreated:  v1.WorkspaceStatus_WORKSPACE_STATUS_CREATED,
		domain.WorkspaceActive:   v1.WorkspaceStatus_WORKSPACE_STATUS_ACTIVE,
		domain.WorkspaceArchived: v1.WorkspaceStatus_WORKSPACE_STATUS_ARCHIVED,
	}
	fileStatuses = map[git.FileStatus]v1.FileStatus{
		git.FileAdded:    v1.FileStatus_FILE_STATUS_ADDED,
		git.FileModified: v1.FileStatus_FILE_STATUS_MODIFIED,
		git.FileDeleted:  v1.FileStatus_FILE_STATUS_DELETED,
		git.FileRenamed:  v1.FileStatus_FILE_STATUS_RENAMED,
	}
	mergeStrategies = map[v1.MergeStrategy]ship.Strategy{
		v1.MergeStrategy_MERGE_STRATEGY_SQUASH: ship.Squash,
		v1.MergeStrategy_MERGE_STRATEGY_MERGE:  ship.Merge,
	}
	shipReasons = map[ship.Reason]v1.ShipErrorReason{
		ship.ReasonBusy:              v1.ShipErrorReason_SHIP_ERROR_REASON_BUSY,
		ship.ReasonNoChanges:         v1.ShipErrorReason_SHIP_ERROR_REASON_NO_CHANGES,
		ship.ReasonConflict:          v1.ShipErrorReason_SHIP_ERROR_REASON_CONFLICT,
		ship.ReasonRemoteRejected:    v1.ShipErrorReason_SHIP_ERROR_REASON_REMOTE_REJECTED,
		ship.ReasonRemoteAuth:        v1.ShipErrorReason_SHIP_ERROR_REASON_REMOTE_AUTH,
		ship.ReasonGHMissing:         v1.ShipErrorReason_SHIP_ERROR_REASON_GH_MISSING,
		ship.ReasonGHUnauthenticated: v1.ShipErrorReason_SHIP_ERROR_REASON_GH_UNAUTHENTICATED,
	}
	outcomes = map[domain.Outcome]v1.Outcome{
		domain.OutcomeCompleted:   v1.Outcome_OUTCOME_COMPLETED,
		domain.OutcomeInterrupted: v1.Outcome_OUTCOME_INTERRUPTED,
		domain.OutcomeFailed:      v1.Outcome_OUTCOME_FAILED,
	}
)

func reverse[K, V comparable](m map[K]V) map[V]K {
	r := make(map[V]K, len(m))
	for k, v := range m {
		r[v] = k
	}

	return r
}

var mergeModesFromProto = reverse(mergeModes)

func projectToProto(p domain.Project) *v1.Project {
	return &v1.Project{
		Id:            p.ID,
		Name:          p.Name,
		RemoteUrl:     p.RemoteURL,
		DefaultBranch: p.DefaultBranch,
		MergeMode:     mergeModes[p.MergeMode],
		CreatedAt:     timestamppb.New(p.CreatedAt),
	}
}

func projectFromProto(r *v1.AddProjectRequest) domain.Project {
	return domain.Project{
		Name:          r.GetName(),
		RemoteURL:     r.GetRemoteUrl(),
		DefaultBranch: r.GetDefaultBranch(),
		MergeMode:     mergeModesFromProto[r.GetMergeMode()],
	}
}

func workspaceToProto(w domain.Workspace) *v1.Workspace {
	return &v1.Workspace{
		Id:             w.ID,
		ProjectId:      w.ProjectID,
		Name:           w.Name,
		Slug:           w.Slug,
		Branch:         w.Branch(),
		Status:         workspaceStatuses[w.Status],
		CreatedAt:      timestamppb.New(w.CreatedAt),
		UpdatedAt:      timestamppb.New(w.UpdatedAt),
		PullRequestUrl: w.PullRequestURL,
		MergeCommit:    w.MergeCommit,
	}
}

func diffToProto(base string, d git.Diff) *v1.Diff {
	return &v1.Diff{
		BaseBranch: base,
		BaseCommit: d.BaseCommit,
		HeadCommit: d.HeadCommit,
		Files: toProtos(d.Files, func(f git.FileDiff) *v1.FileDiff {
			return &v1.FileDiff{
				Path:      f.Path,
				OldPath:   f.OldPath,
				Status:    fileStatuses[f.Status],
				Binary:    f.Binary,
				Additions: int32(f.Additions),
				Deletions: int32(f.Deletions),
				Patch:     f.Patch,
			}
		}),
	}
}

func agentToProto(a domain.Agent) *v1.Agent {
	return &v1.Agent{Provider: a.Provider, Model: a.Model, Effort: a.Effort, Mode: a.Mode, AutoApprove: a.AutoApprove}
}

func agentFromProto(a *v1.Agent) domain.Agent {
	return domain.Agent{Provider: a.GetProvider(), Model: a.GetModel(), Effort: a.GetEffort(), Mode: a.GetMode(), AutoApprove: a.GetAutoApprove()}
}

func chatToProto(c domain.Chat) *v1.Chat {
	return &v1.Chat{
		Id:          c.ID,
		WorkspaceId: c.WorkspaceID,
		Title:       c.Title,
		Agent:       agentToProto(c.Agent),
		CreatedAt:   timestamppb.New(c.CreatedAt),
	}
}

func toProtos[T, P any](items []T, fn func(T) P) []P {
	out := make([]P, len(items))
	for i, item := range items {
		out[i] = fn(item)
	}

	return out
}

// eventToProto leaves the payload unset for event types this schema does not know, so newer events never break a stream.
func eventToProto(e domain.Event) (*v1.Event, error) {
	pe := &v1.Event{
		Id:        e.ID,
		ChatId:    e.ChatID,
		Seq:       e.Seq,
		Author:    e.Author,
		MachineId: e.MachineID,
		CreatedAt: timestamppb.New(e.CreatedAt),
	}

	var err error
	switch e.Type {
	case domain.EventUserMessage:
		var p domain.UserMessage
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_UserMessage{UserMessage: &v1.UserMessage{Text: p.Text}}
	case domain.EventTurnStarted:
		var p domain.TurnStarted
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_TurnStarted{TurnStarted: &v1.TurnStarted{TurnId: p.TurnID, MessageIds: p.MessageIDs, Agent: agentToProto(p.Agent)}}
	case domain.EventAgentText:
		var p domain.AgentText
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_AgentText{AgentText: &v1.AgentText{TurnId: p.TurnID, Text: p.Text}}
	case domain.EventToolCall:
		var p domain.ToolCall
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_ToolCall{ToolCall: &v1.ToolCall{
			TurnId:       p.TurnID,
			CallId:       p.CallID,
			ParentCallId: p.ParentCallID,
			Name:         p.Name,
			Input:        toolInput(p.Input),
		}}
	case domain.EventToolResult:
		var p domain.ToolResult
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_ToolResult{ToolResult: &v1.ToolResult{TurnId: p.TurnID, CallId: p.CallID, Output: p.Output, IsError: p.IsError}}
	case domain.EventTurnEnded:
		var p domain.TurnEnded
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_TurnEnded{TurnEnded: &v1.TurnEnded{
			TurnId:     p.TurnID,
			Outcome:    outcomes[p.Outcome],
			Error:      p.Error,
			DurationMs: p.DurationMS,
			Usage: &v1.Usage{
				InputTokens:      p.Usage.InputTokens,
				OutputTokens:     p.Usage.OutputTokens,
				CacheReadTokens:  p.Usage.CacheReadTokens,
				CacheWriteTokens: p.Usage.CacheWriteTokens,
			},
			CostUsd: p.CostUSD,
			Commit:  p.Commit,
		}}
	case domain.EventPermissionRequested:
		var p domain.PermissionRequested
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_PermissionRequested{PermissionRequested: &v1.PermissionRequested{
			TurnId:    p.TurnID,
			RequestId: p.RequestID,
			CallId:    p.CallID,
			Title:     p.Title,
			Options: toProtos(p.Options, func(o domain.PermissionOption) *v1.PermissionOption {
				return &v1.PermissionOption{Id: o.ID, Name: o.Name, Kind: o.Kind}
			}),
		}}
	case domain.EventPermissionResolved:
		var p domain.PermissionResolved
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_PermissionResolved{PermissionResolved: &v1.PermissionResolved{TurnId: p.TurnID, RequestId: p.RequestID, OptionId: p.OptionID, Auto: p.Auto}}
	case domain.EventNotice:
		var p domain.Notice
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_Notice{Notice: &v1.Notice{TurnId: p.TurnID, Text: p.Text}}
	case domain.EventAgentTextDelta:
		var p domain.AgentTextDelta
		err = json.Unmarshal(e.Payload, &p)
		pe.Payload = &v1.Event_AgentTextDelta{AgentTextDelta: &v1.AgentTextDelta{TurnId: p.TurnID, Text: p.Text}}
	}

	return pe, err
}

// toolInput drops inputs that are not JSON objects, which tool inputs always are.
func toolInput(raw json.RawMessage) *structpb.Struct {
	s := &structpb.Struct{}
	if protojson.Unmarshal(raw, s) != nil {
		return nil
	}

	return s
}

func agentInfoToProto(i acp.Info) *v1.AgentInfo {
	choices := func(cs []acp.Choice) []*v1.AgentChoice {
		return toProtos(cs, func(c acp.Choice) *v1.AgentChoice { return &v1.AgentChoice{Id: c.ID, Name: c.Name} })
	}

	return &v1.AgentInfo{
		Provider:    i.Agent.Name,
		DisplayName: i.Agent.DisplayName,
		Installed:   i.Installed,
		InstallHint: i.Agent.InstallHint,
		Models:      choices(i.Options.Models),
		Modes:       choices(i.Options.Modes),
		Efforts:     choices(i.Options.Efforts),
		Error:       i.Error,
	}
}
