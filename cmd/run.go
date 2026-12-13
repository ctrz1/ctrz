//go:build linux
// +build linux

package cmd

import (
	"fmt"
	"log"

	"ctrz/config"
	"ctrz/runtime"
	"ctrz/spec"
	"ctrz/utils"

	"github.com/spf13/cobra"
)

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Run a new process in an isolated container",
	GroupID: "management",
	Run: func(cmd *cobra.Command, args []string) {
		utils.EnsureRoot()
		conf, confPath := getFlags(cmd)
		skipConf, err := cmd.Flags().GetBool("no-config")
		if err != nil {
			log.Fatal(err)
		}
		conf.Command = &args
		container, err := config.Get(&conf, confPath, skipConf)
		if err != nil {
			log.Fatal(err)
		}
		r, err := runtime.New()
		if err != nil {
			log.Fatal(err)
		}
		if err := r.Run(&container); err != nil {
			if rmErr := r.Remove(&spec.Removal{
				Name:     container.Name,
				All:      false,
				Inactive: false,
				Force:    false,
			}); rmErr != nil {
				log.Fatalf("Run failed: %v\n\nRun could not be cleaned up: %v", err, rmErr)
			}
			log.Fatal(err)
		}
	},
}

func init() {
	rootCmd.AddCommand(runCmd)
	
	runCmd.Flags().BoolP("detach", "d", false, "detach process from terminal")
	runCmd.Flags().Int("cpu", 100, "Limits the CPU usage (in %) of the wrapped process")
	runCmd.Flags().Int("quota", 0, "Configures the runtime quota of a process within a cgroup")
	runCmd.Flags().Int("period", 0, "Determines the time window in which to apply the runtime")
	runCmd.Flags().String("name", "", "name of new container")
	runCmd.Flags().StringArrayP("port", "p", []string{}, "Map host port to container port with '<host-port>:<container-port>'")
	runCmd.Flags().Bool("rm", false, "Container automatically cleans up after finishing")
	runCmd.Flags().StringP("config", "f", "ctrz.yaml", "Path to container config")
	runCmd.Flags().Bool("no-config", false, "Ignore the 'ctrz.yaml' file in the current directory")
	runCmd.Flags().StringArrayP("env", "e", []string{}, "Pass custom environment variables in the from KEY=VALUE")
	runCmd.Flags().Int64("memory", 0, "Limits the maximum memory (in MiB) of the container")
	runCmd.Flags().String("force-ip", "", "Statically assign an IP to a container")
	runCmd.Flags().StringArrayP("volume", "v", []string{}, "Mount volumes in the container using <host-path>:<container-path>:<permissions>")
	runCmd.Flags().String("resolv", "", "Pass a resolv.conf file to use for DNS resolution")
	runCmd.Flags().Bool("nobody", false, "Run the container mapped to user nobody (uid 65534)")
	runCmd.MarkFlagsRequiredTogether("quota", "period")
	runCmd.MarkFlagsMutuallyExclusive("config", "no-config")
	runCmd.MarkFlagsMutuallyExclusive("cpu", "quota")
}

func getFlags(cmd *cobra.Command) (config.CLIOptions, string) {
	var c config.CLIOptions
	detach, err := cmd.Flags().GetBool("detach")
	if err != nil {
		log.Fatal("error retrieving --detach (-d):", err)
	}
	if cmd.Flags().Changed("detach") {
		c.Detach = &detach
	}

	name, err := cmd.Flags().GetString("name")
	if err != nil {
		log.Fatal("error retrieving --name:", err)
	}
	if cmd.Flags().Changed("name") {
		c.Name = &name
	}

	remove, err := cmd.Flags().GetBool("rm")
	if err != nil {
		log.Fatal("error retrieving --rm:", err)
	}
	if cmd.Flags().Changed("rm") {
		c.Remove = &remove
	}

	pm, err := cmd.Flags().GetStringArray("port")
	if err != nil {
		log.Fatal("error retrieving --port (-p)", err)
	}
	if cmd.Flags().Changed("port") {
		c.Ports = &pm
	}

	conf, err := cmd.Flags().GetString("config")
	if err != nil {
		log.Fatal("error retrieving --config:", err)
	}

	env, err := cmd.Flags().GetStringArray("env")
	if err != nil {
		log.Fatal("error retrieving --env (-e):", err)
	}
	if cmd.Flags().Changed("env") {
		c.Environment = &env
	}

	period, err := cmd.Flags().GetInt("period")
	if err != nil {
		log.Fatal(err)
	}
	quota, err := cmd.Flags().GetInt("quota")
	if err != nil {
		log.Fatal(err)
	}
	var maxCpu string
	if period > 0 && quota > 0 {
		maxCpu = fmt.Sprintf("%d %d", quota, period)
		c.CPU = &maxCpu
	} else {
		cpu, err := cmd.Flags().GetInt("cpu")
		if err != nil {
			log.Fatal(err)
		}
		if cpu <= 0 {
			log.Fatal("--cpu flag must have a value bigger than 0")
		}
		quota := cpu * 1000
		maxCpu = fmt.Sprintf("%d 100000", quota)
		if cmd.Flags().Changed("cpu") {
			c.CPU = &maxCpu
		}
	}

	memory, err := cmd.Flags().GetInt64("memory")
	if err != nil {
		log.Fatal("error retrieving --memory:", err)
	}
	if cmd.Flags().Changed("memory") {
		c.MemoryLimit = &memory
	}

	ip, err := cmd.Flags().GetString("force-ip")
	if err != nil {
		log.Fatal("error retrieving --force-ip:", err)
	}
	if cmd.Flags().Changed("force-ip") {
		c.IP = &ip
	}

	volumes, err := cmd.Flags().GetStringArray("volume")
	if err != nil {
		log.Fatal("error retrieving --volume (-v):", err)
	}
	if cmd.Flags().Changed("volume") {
		c.Volumes = &volumes
	}

	resolv, err := cmd.Flags().GetString("resolv")
	if err != nil {
		log.Fatal("error retrieving --resolv:", err)
	}
	if cmd.Flags().Changed("resolv") {
		c.Resolv = &resolv
	} 

	nobody, err := cmd.Flags().GetBool("nobody")
	if err != nil {
		log.Fatal("error retrieving --nobody:", err)
	}
	if cmd.Flags().Changed("nobody") {
		c.Nobody = &nobody
	}

	return c, conf
}
