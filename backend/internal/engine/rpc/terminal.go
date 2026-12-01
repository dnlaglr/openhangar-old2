package rpc

import (
	"context"
	"errors"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/dnlaglr/openhangar/backend/gen/hangar/v1"
	"github.com/dnlaglr/openhangar/backend/internal/engine/terminal"
)

func (s *Server) CreateTerminal(ctx context.Context, req *connect.Request[v1.CreateTerminalRequest]) (*connect.Response[v1.CreateTerminalResponse], error) {
	m := req.Msg
	t, err := s.Terminals.Create(ctx, m.GetWorkspaceId(), m.GetName(), m.GetPreset(), int(m.GetCols()), int(m.GetRows()))
	if err != nil {
		return nil, err
	}

	return connect.NewResponse(&v1.CreateTerminalResponse{Terminal: terminalToProto(t)}), nil
}

func (s *Server) ListTerminals(ctx context.Context, req *connect.Request[v1.ListTerminalsRequest]) (*connect.Response[v1.ListTerminalsResponse], error) {
	l, err := s.Terminals.List(ctx, req.Msg.GetWorkspaceId())
	if err != nil {
		return nil, err
	}
	res := &v1.ListTerminalsResponse{Terminals: toProtos(l.Terminals, terminalToProto), Presets: l.Presets, Runnable: l.Runnable}
	if l.ConfigErr != nil {
		res.ConfigError = l.ConfigErr.Error()
	}

	return connect.NewResponse(res), nil
}

func (s *Server) AttachTerminal(ctx context.Context, req *connect.Request[v1.AttachTerminalRequest], stream *connect.ServerStream[v1.AttachTerminalResponse]) error {
	t, err := s.Terminals.Get(req.Msg.GetTerminalId())
	if err != nil {
		return err
	}
	replay, out, detach := t.Attach()
	defer detach()

	if err := stream.Send(&v1.AttachTerminalResponse{Data: replay}); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case p, ok := <-out:
			if ok {
				if err := stream.Send(&v1.AttachTerminalResponse{Data: p}); err != nil {
					return err
				}
				continue
			}
			if !t.Exited() {
				return connect.NewError(connect.CodeUnavailable, errors.New("viewer fell behind, attach again"))
			}
			code := int32(t.ExitCode())

			return stream.Send(&v1.AttachTerminalResponse{ExitCode: &code})
		}
	}
}

func (s *Server) WriteTerminal(_ context.Context, req *connect.Request[v1.WriteTerminalRequest]) (*connect.Response[v1.WriteTerminalResponse], error) {
	t, err := s.Terminals.Get(req.Msg.GetTerminalId())
	if err != nil {
		return nil, err
	}
	if err := t.Write(req.Msg.GetData()); err != nil {
		return nil, err
	}

	return connect.NewResponse(&v1.WriteTerminalResponse{}), nil
}

func (s *Server) ResizeTerminal(_ context.Context, req *connect.Request[v1.ResizeTerminalRequest]) (*connect.Response[v1.ResizeTerminalResponse], error) {
	cols, rows := int(req.Msg.GetCols()), int(req.Msg.GetRows())
	if err := terminal.CheckSize(cols, rows); err != nil {
		return nil, err
	}
	t, err := s.Terminals.Get(req.Msg.GetTerminalId())
	if err != nil {
		return nil, err
	}
	if err := t.Resize(cols, rows); err != nil {
		return nil, err
	}

	return connect.NewResponse(&v1.ResizeTerminalResponse{}), nil
}

func (s *Server) CloseTerminal(_ context.Context, req *connect.Request[v1.CloseTerminalRequest]) (*connect.Response[v1.CloseTerminalResponse], error) {
	if err := s.Terminals.Close(req.Msg.GetTerminalId()); err != nil {
		return nil, err
	}

	return connect.NewResponse(&v1.CloseTerminalResponse{}), nil
}

func terminalToProto(t *terminal.Terminal) *v1.Terminal {
	pt := &v1.Terminal{Id: t.ID, WorkspaceId: t.WorkspaceID, Name: t.Name, CreatedAt: timestamppb.New(t.CreatedAt)}
	if t.Exited() {
		code := int32(t.ExitCode())
		pt.ExitCode = &code
	}

	return pt
}
