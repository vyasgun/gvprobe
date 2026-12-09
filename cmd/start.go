package cmd

import (
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vyasgun/gvprobe/pkg/constants"
	"github.com/vyasgun/gvprobe/pkg/gvproxy"
	"github.com/vyasgun/gvprobe/pkg/gvproxy/datapath"
	"github.com/vyasgun/gvprobe/pkg/trace"
)

func NewStartCommand() *cobra.Command {
	var backend, configFile string
	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start gvproxy service",
		Long: `Starts gvproxy in the background with a datapath socket for the chosen backend.

With --config, gvproxy also reads the given YAML file, for settings that
have no command line flag (for example stack.blockAllOutbound or
stack.outboundAllow). gvprobe still passes its datapath socket, services
endpoint, PID file and log file as flags, and those override the file.
With a config file gvproxy skips its built-in defaults, including the DHCP
static lease for gvprobe's guest MAC: add it to the file if traces rely on
the guest getting ` + constants.GuestIP + `:

  stack:
    dhcpStaticLeases:
      ` + constants.GuestIP + `: "` + constants.GuestMAC + `"`,
		Run: func(cmd *cobra.Command, args []string) {
			if !slices.Contains(datapath.SupportedBackends, backend) {
				log.Fatalf("backend must be one of: %s", strings.Join(datapath.SupportedBackends, ", "))
			}
			configFile, err := gvproxy.ResolveConfigFile(configFile)
			if err != nil {
				log.Fatalf("failed to start gvproxy: %v", err)
			}
			pid, err := gvproxy.Start(backend, configFile)
			if err != nil {
				if errors.Is(err, gvproxy.ErrGvproxyAlreadyRunning) {
					log.Printf("gvproxy is already running at pid %d", pid)
					return
				}
				log.Fatalf("failed to start gvproxy: %v", err)
			}
			if err := constants.WriteBackend(backend); err != nil {
				log.Printf("warning: could not save backend: %v", err)
			}
			if configFile != "" {
				log.Printf("gvproxy started with pid %d (backend: %s, config: %s)", pid, backend, configFile)
			} else {
				log.Printf("gvproxy started with pid %d (backend: %s)", pid, backend)
			}
		},
	}
	cmd.Flags().StringVar(&backend, "backend", string(trace.BackendVfkit), "gvproxy datapath backend (vfkit, bess, qemu)")
	cmd.Flags().StringVar(&configFile, "config", "", "YAML config file passed to gvproxy with -config")
	return cmd
}
