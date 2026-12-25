//go:build !windows

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A reset runs in a process group of its own, where the terminal's Ctrl+C
// does not reach it: parity has to stop it.
func TestCtrlCStopsTheReset(t *testing.T) {
	config, dir := project(t, statusApp(t, 200), statusApp(t, 200))
	pidFile := filepath.Join(filepath.Dir(config), "pid")
	body, _ := os.ReadFile(config)
	body = bytes.ReplaceAll(body, []byte("}\n"), []byte(", reset: 'sleep 60 & echo $! > pid; wait'}\n"))
	if err := os.WriteFile(config, body, 0o644); err != nil {
		t.Fatal(err)
	}

	child := make(chan int, 1)
	go func() {
		for range 100 {
			data, _ := os.ReadFile(pidFile)
			if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
				child <- pid
				_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		child <- 0
	}()

	var out, errOut bytes.Buffer
	if code := execute([]string{"run", "-c", config, "--scenarios", dir}, &out, &errOut); code != exitError || !strings.Contains(errOut.String(), "stopped before the end") {
		t.Errorf("exited %d: %s", code, errOut.String())
	}
	pid := <-child
	if pid == 0 {
		t.Fatal("the reset did not start")
	}
	for range 40 {
		if syscall.Kill(pid, 0) != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("the reset still runs")
}
