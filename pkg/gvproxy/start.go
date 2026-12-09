package gvproxy

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/vyasgun/gvprobe/pkg/constants"
)

var (
	ErrGvproxyAlreadyRunning = errors.New("gvproxy is already running")

	errExitedDuringStartup = errors.New("gvproxy exited during startup")
)

// StartupTimeout bounds how long Start waits for gvproxy to become ready.
// gvproxy exits within milliseconds on fatal errors (an invalid config file,
// a busy port, a leftover socket) and is ready about as fast otherwise.
const StartupTimeout = 5 * time.Second

// Start launches gvproxy with a datapath socket for backend. configFile, when
// non-empty, is passed to gvproxy with -config (see NewCommand).
func Start(backend, configFile string) (int, error) {
	pid, err := readPIDFromFile()
	if err == nil {
		if runningGvproxyByPID(pid) {
			return pid, ErrGvproxyAlreadyRunning
		}
		log.Printf("removing invalid pid file %s", constants.GvproxyPidFile)
		_ = os.Remove(constants.GvproxyPidFile)
	} else if errors.Is(err, errInvalidPIDFile) {
		log.Printf("removing invalid pid file %s", constants.GvproxyPidFile)
		_ = os.Remove(constants.GvproxyPidFile)
	}

	// A SIGKILLed gvproxy leaves its listen socket behind; gvproxy refuses
	// to start ("already exists") when it finds one. We just confirmed no
	// gvproxy is running, so the file is stale - remove it.
	if stale := backendListenSocket(backend); stale != "" {
		if _, err := os.Stat(stale); err == nil {
			log.Printf("removing stale gvproxy socket %s", stale)
			_ = os.Remove(stale)
		}
	}

	cmd := NewCommand(backend, configFile)
	runCmd, err := RunCommand(cmd)
	if err != nil {
		return 0, fmt.Errorf("failed to start gvproxy: %w", err)
	}
	pid = runCmd.Process.Pid
	// Reap gvproxy if it exits while we wait: an unreaped child still looks
	// like a running process, so polling alone can't see it exit.
	exited := make(chan struct{})
	go func() {
		_ = runCmd.Wait()
		close(exited)
	}()

	if err := waitForReady(pid, exited, StartupTimeout, gvproxyReady); err != nil {
		if errors.Is(err, errExitedDuringStartup) {
			return 0, fmt.Errorf("%w: %s", err,
				startupFailureReason(constants.GvproxyLogFile, constants.GvproxyStderrFile))
		}
		return 0, err
	}
	return pid, nil
}

// waitForReady polls ready until it reports pid ready, gvproxy exits (exited
// is closed), or timeout passes.
func waitForReady(pid int, exited <-chan struct{}, timeout time.Duration, ready func(pid int) bool) error {
	deadline := time.Now().Add(timeout)
	for {
		select {
		case <-exited:
			return errExitedDuringStartup
		default:
		}
		if ready(pid) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("gvproxy (pid %d) not ready after %s, see %s", pid, timeout, constants.GvproxyLogFile)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// gvproxyReady reports whether gvproxy has written pid to its PID file (which
// status and stop rely on) and its services API answers.
func gvproxyReady(pid int) bool {
	filePID, err := readPIDFromFile()
	if err != nil || filePID != pid {
		return false
	}
	client := http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Get(constants.LeasesURL)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return true
}

// backendListenSocket returns the socket gvproxy listens on for backend.
func backendListenSocket(backend string) string {
	switch backend {
	case "bess":
		return constants.BessSocket
	case "qemu":
		return constants.QemuSocket
	default:
		return constants.VfkitSocket
	}
}

// startupFailureReason explains why gvproxy exited during startup. Errors
// gvproxy hits before it opens its log file (an unreadable or invalid config
// file) are only on its stderr, so that is checked first, then the log.
func startupFailureReason(logFile, stderrFile string) string {
	if msg, ok := fatalLine(stderrFile); ok {
		return msg
	}
	if msg, ok := fatalLine(logFile); ok {
		return msg
	}
	return fmt.Sprintf("see %s and %s", logFile, stderrFile)
}

// fatalLine extracts the first level=fatal message from a gvproxy log file.
func fatalLine(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.Contains(line, "level=fatal") {
			// keep only the message part of the logfmt line
			if idx := strings.Index(line, "level=fatal msg="); idx >= 0 {
				return strings.Trim(strings.TrimPrefix(line[idx:], "level=fatal msg="), `"`), true
			}
			return line, true
		}
	}
	return "", false
}
