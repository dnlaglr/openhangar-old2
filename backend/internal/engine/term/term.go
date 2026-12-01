// Package term runs a command in a pseudo-terminal and fans its output out to any number of viewers,
// keeping recent output so a viewer that attaches later sees the current screen.
package term

import (
	"fmt"
	"os/exec"
	"sync"
	"time"

	"github.com/aymanbagabas/go-pty"
)

// scrollback is how much recent output is kept for replay. The buffer is trimmed only when it reaches
// twice this, so trimming stays cheap.
const scrollback = 1 << 20

// viewerQueue is how many chunks a viewer may fall behind before it is dropped; it reattaches and gets the replay.
const viewerQueue = 256

// drainGrace bounds how long output is drained after the process exits, in case something it started
// still holds the terminal open.
const drainGrace = 2 * time.Second

type Session struct {
	pty  pty.Pty
	cmd  *pty.Cmd
	done chan struct{} // closed once the process exited and its output is drained
	code int           // set before done closes

	mu     sync.Mutex
	buf    []byte
	subs   map[chan []byte]struct{}
	exited bool
}

// Start runs argv in dir in a new pseudo-terminal of cols x rows. Starting at the viewer's size matters:
// resizing a ConPTY right after it starts scrambles the first screen.
func Start(dir string, env []string, cols, rows int, argv []string) (*Session, error) {
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, err
	}
	p, err := pty.New()
	if err != nil {
		return nil, fmt.Errorf("new pty: %w", err)
	}
	if err := p.Resize(cols, rows); err != nil {
		p.Close()
		return nil, fmt.Errorf("resize pty: %w", err)
	}
	c := p.Command(path, argv[1:]...)
	c.Dir, c.Env = dir, env
	if err := c.Start(); err != nil {
		p.Close()
		return nil, fmt.Errorf("start %s: %w", argv[0], err)
	}
	releaseTTY(p)

	s := &Session{pty: p, cmd: c, done: make(chan struct{}), subs: map[chan []byte]struct{}{}}
	pumped := make(chan struct{})
	go s.pump(pumped)
	go s.wait(pumped)

	return s, nil
}

func (s *Session) Done() <-chan struct{}       { return s.done }
func (s *Session) Resize(cols, rows int) error { return s.pty.Resize(cols, rows) }

func (s *Session) Write(p []byte) error {
	_, err := s.pty.Write(p)
	return err
}

// ExitCode blocks until the process has exited; it is -1 when the process was killed by a signal.
func (s *Session) ExitCode() int {
	<-s.done
	return s.code
}

// Attach returns the recent output and a channel of everything after it. The channel closes when the
// process exits (Done is closed by then) or when the viewer falls too far behind.
func (s *Session) Attach() (replay []byte, out <-chan []byte, detach func()) {
	ch := make(chan []byte, viewerQueue)
	s.mu.Lock()
	replay = append([]byte(nil), s.buf...)
	if s.exited {
		close(ch)
	} else {
		s.subs[ch] = struct{}{}
	}
	s.mu.Unlock()

	return replay, ch, func() {
		s.mu.Lock()
		s.drop(ch)
		s.mu.Unlock()
	}
}

func (s *Session) pump(pumped chan<- struct{}) {
	defer close(pumped)
	b := make([]byte, 32<<10)
	for {
		n, err := s.pty.Read(b)
		if n > 0 {
			s.broadcast(append([]byte(nil), b[:n]...))
		}
		if err != nil {
			return
		}
	}
}

func (s *Session) broadcast(p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf = append(s.buf, p...)
	if len(s.buf) >= 2*scrollback {
		s.buf = append([]byte(nil), s.buf[len(s.buf)-scrollback:]...)
	}
	for ch := range s.subs {
		select {
		case ch <- p:
		default:
			s.drop(ch)
		}
	}
}

// wait reaps the process, then closes done before closing viewer channels, so a viewer whose channel
// closed because of exit always sees Done closed.
func (s *Session) wait(pumped <-chan struct{}) {
	_ = s.cmd.Wait()
	s.code = -1
	if st := s.cmd.ProcessState; st != nil {
		s.code = st.ExitCode()
	}
	select {
	case <-pumped:
	case <-time.After(drainGrace):
	}
	_ = s.pty.Close()
	<-pumped
	close(s.done)

	s.mu.Lock()
	s.exited = true
	for ch := range s.subs {
		s.drop(ch)
	}
	s.mu.Unlock()
}

// drop removes and closes a viewer channel. Callers hold s.mu.
func (s *Session) drop(ch chan []byte) {
	if _, ok := s.subs[ch]; ok {
		delete(s.subs, ch)
		close(ch)
	}
}
