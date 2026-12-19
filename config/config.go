package config

import (
	"ctrz/spec"
	"fmt"
	"log/slog"
)

type CLIOptions struct {
	Name        *string   `json:"name"`
	CPU         *string   `json:"cpu"`
	Command     *[]string `json:"command"`
	Remove      *bool     `json:"remove"`
	Detach      *bool     `json:"detached"`
	Ports       *[]string `json:"ports"`
	Environment *[]string `json:"environment"`
	MemoryLimit *int64    `json:"memory-limit"`
	IP          *string   `json:"force-ip"`
	Volumes     *[]string `json:"volumes"`
	Resolv      *string   `json:"resolv"`
	Nobody      *bool     `json:"nobody"`
}

func Get(cont *CLIOptions, confPath string, skipConfig bool) (spec.ContainerSpec, error) {
	var c *spec.ContainerSpec
	var err error
	if !skipConfig {
		c, err = load(confPath)
		if err != nil && confPath != defaultConfPath {
			slog.Warn(fmt.Sprintf("Unable to load config at '%s': %v", confPath, err))
		}
	}

	return merge(cont, c), nil
}
