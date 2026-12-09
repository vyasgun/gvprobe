package gvproxy

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestNewCommandWithoutConfig(t *testing.T) {
	c := NewCommand("vfkit", "")
	args := c.ToCmdline()
	if slices.Contains(args, "-config") {
		t.Fatalf("unexpected -config in %q", args)
	}
	if !slices.Contains(args, "-ssh-port") {
		t.Fatalf("expected -ssh-port in %q", args)
	}
}

func TestNewCommandWithConfig(t *testing.T) {
	c := NewCommand("qemu", "/tmp/filter.yaml")
	args := c.ToCmdline()
	if len(args) < 2 || args[0] != "-config" || args[1] != "/tmp/filter.yaml" {
		t.Fatalf("expected args to start with -config /tmp/filter.yaml, got %q", args)
	}
	// gvprobe's own sockets and services endpoint are still passed and
	// override the file.
	for _, flag := range []string{"-listen-qemu", "-services", "-pid-file", "-log-file"} {
		if !slices.Contains(args, flag) {
			t.Fatalf("expected %s in %q", flag, args)
		}
	}
}

func TestResolveConfigFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "filter.yaml")
	if err := os.WriteFile(file, []byte("stack: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("empty", func(t *testing.T) {
		got, err := ResolveConfigFile("")
		if err != nil || got != "" {
			t.Fatalf("got %q, %v; want empty, nil", got, err)
		}
	})
	t.Run("relative path becomes absolute", func(t *testing.T) {
		t.Chdir(dir)
		got, err := ResolveConfigFile("filter.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if !filepath.IsAbs(got) || filepath.Base(got) != "filter.yaml" {
			t.Fatalf("got %q, want an absolute path to filter.yaml", got)
		}
	})
	t.Run("missing file", func(t *testing.T) {
		if _, err := ResolveConfigFile(filepath.Join(dir, "nope.yaml")); err == nil {
			t.Fatal("expected an error for a missing file")
		}
	})
	t.Run("directory", func(t *testing.T) {
		if _, err := ResolveConfigFile(dir); err == nil {
			t.Fatal("expected an error for a directory")
		}
	})
}

func TestStartupFailureReasonPrefersStderr(t *testing.T) {
	dir := t.TempDir()
	stderr := filepath.Join(dir, "stderr")
	log := filepath.Join(dir, "log")
	if err := os.WriteFile(stderr, []byte("time=x level=fatal msg=\"failed to parse configuration: yaml: line 2\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := startupFailureReason(log, stderr)
	if want := "failed to parse configuration: yaml: line 2"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestStartupFailureReasonFallsBackToLog(t *testing.T) {
	dir := t.TempDir()
	stderr := filepath.Join(dir, "stderr")
	log := filepath.Join(dir, "log")
	if err := os.WriteFile(log, []byte("level=info msg=up\nlevel=fatal msg=\"listen: address in use\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := startupFailureReason(log, stderr)
	if want := "listen: address in use"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWaitForReadyWhenReady(t *testing.T) {
	calls := 0
	ready := func(int) bool { calls++; return calls >= 3 }
	if err := waitForReady(42, make(chan struct{}), time.Second, ready); err != nil {
		t.Fatalf("expected ready, got %v", err)
	}
}

func TestWaitForReadyWhenExited(t *testing.T) {
	exited := make(chan struct{})
	close(exited)
	err := waitForReady(42, exited, time.Second, func(int) bool { return false })
	if !errors.Is(err, errExitedDuringStartup) {
		t.Fatalf("expected errExitedDuringStartup, got %v", err)
	}
}

func TestWaitForReadyTimeout(t *testing.T) {
	err := waitForReady(42, make(chan struct{}), 100*time.Millisecond, func(int) bool { return false })
	if err == nil || errors.Is(err, errExitedDuringStartup) {
		t.Fatalf("expected a timeout error, got %v", err)
	}
}
