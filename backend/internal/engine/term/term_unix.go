//go:build unix

package term

import (
	"syscall"
	"time"

	"github.com/aymanbagabas/go-pty"
)

// releaseTTY closes the engine's copy of the terminal side, so reads see EOF once the process and
// everything it started have let go, instead of losing the last output to an early Close.
func releaseTTY(p pty.Pty) {
	if u, ok := p.(pty.UnixPty); ok {
		_ = u.Slave().Close()
	}
}

// Kill hangs up the process's session, as closing a terminal window does, and kills it after grace.
// go-pty starts the process as a session leader, so its process group holds everything it started
// that didn't move to a group of its own; the kernel hangs up the terminal's foreground group with it.
func (s *Session) Kill(grace time.Duration) {
	select {
	case <-s.done:
		return
	default:
	}
	pgid := s.cmd.Process.Pid
	_ = syscall.Kill(-pgid, syscall.SIGHUP)
	select {
	case <-s.done:
		return
	case <-time.After(grace):
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	<-s.done
}
