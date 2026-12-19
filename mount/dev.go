//go:build linux

package mount

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// https://www.kernel.org/doc/Documentation/admin-guide/devices.txt
var devices = []string{"null", "zero", "full", "random", "urandom", "tty"}

func DevNodes(rootfs string) error {
	dev := filepath.Join(rootfs, "dev")
	if err := os.MkdirAll(dev, 0o755); err != nil {
		return err
	}
	for _, d := range devices {
		f, err := os.OpenFile(filepath.Join(dev, d), os.O_CREATE|os.O_WRONLY, 0o666)
		if err != nil {
			return fmt.Errorf("Error creating /dev/%s placeholder: %w\n", d, err)
		}
		defer func() {
			err = errors.Join(err, f.Close())
		}()
	}
	return linkFd(rootfs)
}

func Dev(rootfs string) error {
	for _, d := range devices {
		err := syscall.Mount("/dev/"+d, filepath.Join(rootfs, "dev", d), "", syscall.MS_BIND, "")
		if err != nil {
			return fmt.Errorf("Error binding /dev/%s: %w\n", d, err)
		}
	}
	return nil
}

func linkFd(rootfs string) error {
	fd := filepath.Join(rootfs, "proc", "self", "fd")
	dev := filepath.Join(rootfs, "dev")

	links := make(map[int]string)
	links[0] = "stdin"
	links[1] = "stdout"
	links[2] = "stderr"

	for k, v := range links {
		if err := os.Symlink(filepath.Join(fd, strconv.Itoa(k)), filepath.Join(dev, v)); err != nil {
			return fmt.Errorf("Error creating /dev/%s: %w\n", v, err)
		}
	}
	return nil
}
