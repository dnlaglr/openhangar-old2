package term

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func readAll(t *testing.T, s *Session, until func(string) bool) string {
	t.Helper()
	replay, out, detach := s.Attach()
	defer detach()

	got := string(replay)
	timeout := time.After(10 * time.Second)
	for !until(got) {
		select {
		case p, ok := <-out:
			if !ok {
				return got
			}
			got += string(p)
		case <-timeout:
			t.Fatalf("timed out; output so far: %q", got)
		}
	}

	return got
}

func TestOutputReachesViewerAndExitCodeIsKept(t *testing.T) {
	s, err := Start(t.TempDir(), os.Environ(), 80, 24, []string{"sh", "-c", "echo hangar-ok; exit 3"})
	if err != nil {
		t.Fatal(err)
	}

	got := readAll(t, s, func(string) bool { return false })
	if !strings.Contains(got, "hangar-ok") {
		t.Errorf("output %q does not contain hangar-ok", got)
	}
	if code := s.ExitCode(); code != 3 {
		t.Errorf("exit code = %d, want 3", code)
	}
}

func TestKillEndsBackgroundChildren(t *testing.T) {
	s, err := Start(t.TempDir(), os.Environ(), 80, 24, []string{"sh", "-c", "sleep 60 & echo child=$!; wait"})
	if err != nil {
		t.Fatal(err)
	}

	got := readAll(t, s, func(got string) bool { return strings.Contains(got, "\n") })
	pid, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(got), "child=")))
	if err != nil {
		t.Fatalf("parse child pid from %q: %v", got, err)
	}

	s.Kill(time.Second)
	if running(pid) {
		t.Fatalf("background child %d still running after Kill", pid)
	}
}

// running treats a zombie as gone: it has exited and only waits for init to reap it.
func running(pid int) bool {
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))

	return len(fields) > 0 && fields[0] != "Z"
}
