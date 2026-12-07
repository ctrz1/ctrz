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

type volumeController interface {
	bindMount(source, target string, flags uintptr) error
	setReadOnly(target string, recursive bool) error
	unmount(target string) error
}

type sysController struct{}

var _ volumeController = sysController{}

func (sysController) bindMount(source, target string, flags uintptr) error {
	return unix.Mount(source, target, "", flags, "")
}

func (sysController) setReadOnly(target string, recursive bool) error {
	attr := &unix.MountAttr{
		Attr_set: unix.MOUNT_ATTR_RDONLY,
	}

	var flags uint
	if recursive {
		flags = unix.AT_RECURSIVE
	}

	return unix.MountSetattr(unix.AT_FDCWD, target, flags, attr)
}

func (sysController) unmount(target string) error {
	return unix.Unmount(target, unix.MNT_DETACH)
}

func MountVolumes(volumes []string, rootfs string) error {
	return mountVolumes(sysController{}, volumes, rootfs)
}

func mountVolumes(c volumeController, volumes []string, rootfs string) error {
	vol, err := parseVolumes(volumes)
	if err != nil {
		return fmt.Errorf("parsing volumes: %w", err)
	}
	for _, v := range vol {
		if err := mount(c, v, rootfs); err != nil {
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
				return nil, fmt.Errorf("invalid volume definition: %s", v)
			}
		case 2:
			tmp.hostPath = s[0]
			tmp.containerPath = s[1]
			tmp.readOnly = false
		default:
			return nil, fmt.Errorf("invalid volume definition: %s", v)
		}
		vol = append(vol, tmp)
	}
	return vol, nil
}

func mount(c volumeController, vol volume, rootfs string) error {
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
	if info.IsDir() {
		flags |= unix.MS_REC
	}

	if err := createMountPoint(info, target); err != nil {
		return err
	}

	if err := c.bindMount(vol.hostPath, target, flags); err != nil {
		return fmt.Errorf("Error binding mount: %w\n", err)
	}

	if vol.readOnly {
		if err := c.setReadOnly(target, info.IsDir()); err != nil {
			return errors.Join(
				fmt.Errorf("Error making bind mount read-only: %w\n", err),
				wrapUnmountError(c.unmount(target)),
			)
		}
	}

	return nil
}

func createMountPoint(info os.FileInfo, target string) error {
	if info.IsDir() {
		if err := os.MkdirAll(target, 0o755); err != nil {
			return fmt.Errorf("Error creating target: %w\n", err)
		}
		return nil
	}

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
	return nil
}

func wrapUnmountError(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("Error during mount cleanup\n: %w", err)
}
