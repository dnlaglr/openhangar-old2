package acp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/coder/acp-go-sdk"

	"github.com/dnlaglr/openhangar/backend/internal/engine/sandbox"
)

const probeTimeout = 30 * time.Second

// Catalog reports which agents are installed in the runtime and what their sessions offer.
// Options come from a throwaway session/new and are cached once a probe succeeds.
type Catalog struct {
	Runtime sandbox.Runtime
	// Native agents are driven without ACP, so the catalog only checks that they are installed.
	Native []Agent

	mu      sync.Mutex
	options map[string]Options
}

type Info struct {
	Agent     Agent
	Installed bool
	Options   Options
	// Error says why the options could not be read from an installed agent, for example because it needs a sign-in.
	Error string
}

func (c *Catalog) List(ctx context.Context) []Info {
	infos := make([]Info, len(c.Native)+len(Agents))
	var wg sync.WaitGroup
	for i, a := range c.Native {
		wg.Go(func() { infos[i] = Info{Agent: a, Installed: Installed(ctx, c.Runtime, a.Command)} })
	}
	for i, a := range Agents {
		wg.Go(func() { infos[len(c.Native)+i] = c.info(ctx, a) })
	}
	wg.Wait()

	return infos
}

func (c *Catalog) info(ctx context.Context, a Agent) Info {
	info := Info{Agent: a, Installed: Installed(ctx, c.Runtime, a.Command)}
	if !info.Installed {
		return info
	}

	c.mu.Lock()
	opts, ok := c.options[a.Name]
	c.mu.Unlock()
	if ok {
		info.Options = opts
		return info
	}

	opts, err := probe(ctx, c.Runtime, a)
	if err != nil {
		info.Error = err.Error()
		return info
	}
	c.mu.Lock()
	if c.options == nil {
		c.options = map[string]Options{}
	}
	c.options[a.Name] = opts
	c.mu.Unlock()
	info.Options = opts

	return info
}

// Installed reports whether bin is on PATH inside the runtime.
func Installed(ctx context.Context, rt sandbox.Runtime, bin string) bool {
	_, err := sandbox.Output(ctx, rt, sandbox.Spec{}, sandbox.Cmd{Name: "sh", Args: []string{"-c", `command -v "$1"`, "sh", bin}})

	return err == nil
}

func probe(ctx context.Context, rt sandbox.Runtime, a Agent) (Options, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	cwd, err := sandbox.Output(ctx, rt, sandbox.Spec{}, sandbox.Cmd{Name: "pwd"})
	if err != nil {
		return Options{}, err
	}
	proc, err := rt.Exec(ctx, sandbox.Spec{}, sandbox.Cmd{Name: a.Command, Args: a.Args})
	if err != nil {
		return Options{}, err
	}
	defer func() {
		_ = proc.Stdin().Close()
		_ = proc.Kill()
		_ = proc.Wait()
	}()

	ignore := newTurn(ctx, "", nil, nil)
	ignore.replaying = true
	conn := acp.NewClientSideConnection(ignore, proc.Stdin(), proc.Stdout())
	if _, err := conn.Initialize(ctx, acp.InitializeRequest{ProtocolVersion: acp.ProtocolVersionNumber}); err != nil {
		return Options{}, fmt.Errorf("initialize: %w", err)
	}
	resp, err := conn.NewSession(ctx, acp.NewSessionRequest{Cwd: cwd, McpServers: []acp.McpServer{}})
	if err != nil {
		return Options{}, fmt.Errorf("new session: %w", errors.Join(err, ctx.Err()))
	}

	return newSessionOptions(resp.ConfigOptions, resp.Modes).Options, nil
}
