package machine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/victorlazari/iroost/internal/profile"
)

func TestATimeoutAlsoEndsWhatTheScriptLeftRunning(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	// The script starts a child, says its pid, and waits for it.
	out, err := Host{Home: t.TempDir()}.Run(ctx, profile.Profile{Type: profile.Local}, "sleep 30 & echo $!; wait")
	if err == nil {
		t.Fatal("a timeout is an error")
	}
	pid, convErr := strconv.Atoi(strings.TrimSpace(out))
	if convErr != nil {
		t.Fatalf("fixture: no pid in %q", out)
	}
	defer syscall.Kill(pid, syscall.SIGKILL)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the script's child %d still runs", pid)
}

func TestOnlyAnSSHProfileGetsTheSharedConnectionsFolder(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	cm := filepath.Join(home, ".ssh", "cm")
	if _, err := (Host{Home: home}).Run(context.Background(), profile.Profile{Type: profile.Local}, "true"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cm); err == nil {
		t.Fatal("a local profile needs no ssh folder")
	}
	if _, err := (Host{Home: home}).Run(context.Background(), profile.Profile{Type: profile.SSH, Host: "me@box"}, "true"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(cm)
	if err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("~/.ssh/cm: %v, mode %v, want a folder only its owner reads", err, st)
	}
}
