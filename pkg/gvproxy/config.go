package gvproxy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	gvproxytypes "github.com/containers/gvisor-tap-vsock/pkg/types"
	"github.com/vyasgun/gvprobe/pkg/constants"
)

func NewDefaulCommand() gvproxytypes.GvproxyCommand {
	return NewCommand("vfkit", "")
}

// NewCommand builds a gvproxy command with one datapath listen socket for backend.
// Supported backends: vfkit (default), bess, qemu.
//
// configFile, when non-empty, is passed to gvproxy with -config. gvprobe's
// datapath socket, services endpoint, PID file and log file are still passed
// as flags and override the file. gvproxy skips its built-in defaults (DHCP
// static lease, SSH forward, internal DNS zones) in that mode.
func NewCommand(backend, configFile string) gvproxytypes.GvproxyCommand {
	if backend == "" {
		backend = "vfkit"
	}
	cmd := gvproxytypes.NewGvproxyCommand()
	cmd.ConfigFile = configFile
	cmd.PidFile = constants.GvproxyPidFile
	cmd.LogFile = constants.GvproxyLogFile
	cmd.Debug = true
	cmd.SSHPort = constants.GvproxySSHPort
	switch backend {
	case "bess":
		cmd.AddBessSocket(fmt.Sprintf("unixpacket://%s", constants.BessSocket))
	case "qemu":
		cmd.AddQemuSocket(fmt.Sprintf("unix://%s", constants.QemuSocket))
	default:
		cmd.AddVfkitSocket(fmt.Sprintf("unixgram://%s", constants.VfkitSocket))
	}
	cmd.AddServiceEndpoint(constants.GvproxyServicesListen)
	return cmd
}

// ResolveConfigFile checks that path names a readable regular file and
// returns it as an absolute path. An empty path means no config file.
func ResolveConfigFile(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("config file %s: %w", path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", fmt.Errorf("config file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("config file %s is not a regular file", abs)
	}
	f, err := os.Open(abs)
	if err != nil {
		return "", fmt.Errorf("config file: %w", err)
	}
	_ = f.Close()
	return abs, nil
}

// RunCommand starts gvproxy in the background. Its stderr goes to
// constants.GvproxyStderrFile: errors gvproxy hits before it opens its log
// file, such as an unreadable or invalid config file, only show up there.
func RunCommand(cmd gvproxytypes.GvproxyCommand) (*exec.Cmd, error) {
	runCmd := cmd.Cmd("gvproxy")
	runCmd.Env = os.Environ()
	stderr, err := os.Create(constants.GvproxyStderrFile)
	if err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", constants.GvproxyStderrFile, err)
	}
	// gvproxy gets its own copy of the descriptor when it starts.
	defer func() { _ = stderr.Close() }()
	runCmd.Stderr = stderr
	if err := runCmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start gvproxy: %v", err)
	}
	return runCmd, nil
}
