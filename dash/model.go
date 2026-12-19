package dash

import (
	"ctrz/spec"
	"time"
)

type dashboard struct {
	name        string
	pid         int
	cgroupPath  string
	controllers map[string]bool
	container   spec.Container
}

type previous struct {
	cpuUsec uint64
	cpuTime time.Time
	haveCPU bool

	received    uint64
	sent        uint64
	networkTime time.Time
	haveNetwork bool
}

type container struct {
    Name   string `json:"name"`
    Status string `json:"status"`
}
