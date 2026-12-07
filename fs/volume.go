//go:build linux

package fs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

type volume struct {
	hostPath      string
	containerPath string
	readOnly      bool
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
			case "ro":
				tmp.readOnly = true
			case "rw":
				tmp.readOnly = false
			default:
				return nil, fmt.Errorf("Invalid volume definition: %s", v)
			}
		case 2:
			tmp.hostPath = s[0]
			tmp.containerPath = s[1]
			tmp.readOnly = false
		default:
			return nil, fmt.Errorf("Invalid volume definition: %s", v)
		}
		vol = append(vol, tmp)
	}
	return vol, nil
}

func mount(vol volume, rootfs string) error {
	info, err := os.Lstat(vol.hostPath)
	if err != nil {
		return fmt.Errorf("Stat volume source: %w\n", err)
	}

	if !info.Mode().IsRegular() && !info.IsDir() {
		return fmt.Errorf("Only directories and regular files can be mounted\n")
	}

	cleanPath := filepath.Clean("/" + vol.containerPath)
	relPath := strings.TrimPrefix(cleanPath, "/")

	if relPath == "" {
		return fmt.Errorf("Mounting over container root is not allowed\n")
	}

	target := filepath.Join(rootfs, relPath)

	flags := uintptr(unix.MS_BIND)

	if err := createMountPoint(info, target, &flags); err != nil {
		return err
	}

	if err := unix.Mount(vol.hostPath, target, "", flags, ""); err != nil {
		return fmt.Errorf("bind mount: %w\n", err)
	}

	if vol.readOnly {
		if err := roMount(info, target); err != nil {
			return err
		}
	}

	return nil
}

func createMountPoint(info os.FileInfo, target string, flags *uintptr) error {
	if info.IsDir() {
		*flags |= unix.MS_REC
		if err := os.MkdirAll(target, 0o755); err != nil {
			return fmt.Errorf("Error creating target: %w\n", err)
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("Error creating target directory: %w\n", err)
		}
		f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			return fmt.Errorf("Error creating target file: %w\n", err)
		}
		if err := f.Close(); err != nil {
			return fmt.Errorf("Error closing target file: %w\n", err)
		}
	}
	return nil
}

func roMount(info os.FileInfo, target string) error {
	attr := &unix.MountAttr{
		Attr_set: unix.MOUNT_ATTR_RDONLY,
	}

	mountFlags := uint(0)
	if info.IsDir() {
		mountFlags = unix.AT_RECURSIVE
	}

	if err := unix.MountSetattr(
		unix.AT_FDCWD,
		target,
		mountFlags,
		attr,
	); err != nil {
		unmountErr := unix.Unmount(target, unix.MNT_DETACH)

		return errors.Join(
			fmt.Errorf("Error making bind mount read-only: %w\n", err),
			wrapUnmountError(unmountErr),
		)
	}
	return nil
}

func wrapUnmountError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("Error during mount cleanup\n: %w", err)
}
