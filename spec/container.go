package spec

// Actual container
type Container struct {
	PID         int           `json:"pid"`
	Spec        ContainerSpec `json:"containerSpec"`
	StartTime   uint64        `json:"startTime"`
	Started     int64         `json:"started"`
	Cgroup      string        `json:"cgroup"`
	NetworkSpec Network       `json:"network"`
	ProcStats   ProcStats     `json:"process"`
}

// Specification based on user input
type ContainerSpec struct {
	Name        string   `json:"name"`
	CPU         string   `json:"cpu"`
	Command     []string `json:"command"`
	Remove      bool     `json:"remove"`
	Detach      bool     `json:"detached"`
	Ports       []string `json:"ports"`
	Environment []string `json:"environment"`
	MemoryLimit int64    `json:"memory-limit"`
	IP          string   `json:"static-ip"`
	Volumes     []string `json:"volumes"`
	Resolv      string   `json:"resolv"`
	Nobody      bool     `json:"nobody"`
}

type Removal struct {
	Name     string
	Force    bool
	All      bool
	Inactive bool
}

type ContainerSocket struct {
	IP          string
	ID          string
	Env         []string
	ExposePorts bool
	Volumes     []string
	Resolv      string
	CmdPath     string
}
