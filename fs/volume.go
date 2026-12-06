package fs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type volume struct {
	hostPath      string
	containerPath string
	perm          os.FileMode
}

func MountVolumes(volumes []string, rootfs string) error {
	vol, err := parseVolumes(volumes)
	if err != nil {
		return fmt.Errorf("Error parsing volumes: %v\n", err)
	}
	for _, v := range vol {
		if err := mount(v, rootfs); err != nil {
			return err
		}
	}
	return nil
}

func parseVolumes(volumes []string) ([]volume, error) {
	var vol []volume
	for _, v := range volumes {
		s := strings.Split(v, ":")
		var tmp volume
		switch len(s) {
		case 3:
			tmp.hostPath = s[0]
			tmp.containerPath = s[1]
			switch s[2] {
			case "wo":
				tmp.perm = 0o200
			case "ro":
				tmp.perm = 0o400
			case "rw":
				tmp.perm = 0o600
			default:
				tmp.perm = 0o700
			}
		case 2:
			tmp.hostPath = s[0]
			tmp.containerPath = s[1]
			tmp.perm = 0o700
		default:
			return nil, fmt.Errorf("Invalid volume definition: %s", v)
		}
		vol = append(vol, tmp)
	}
	return vol, nil
}

func mount(vol volume, rootfs string) error {
	f, err := os.Stat(vol.hostPath)
	if err != nil {
		return err
	}

	if f.IsDir() {
		return copyDir(vol.hostPath, filepath.Join(rootfs, vol.containerPath), vol.perm)
	}

	return copyFile(vol.hostPath, filepath.Join(rootfs, vol.containerPath), vol.perm)
}
