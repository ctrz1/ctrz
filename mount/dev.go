package mount

import (
	"fmt"
	"log"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// https://www.kernel.org/doc/Documentation/admin-guide/devices.txt

func Dev() error {
	if err := os.MkdirAll("/dev", 0o755); err != nil {
		log.Fatalf("Error creating /dev directory: %v\n", err)
	}

	if err := syscall.Mknod("/dev/null", syscall.S_IFCHR|0o666, int(unix.Mkdev(1, 3))); err != nil {
		return fmt.Errorf("Error creating /dev/null: %w\n", err)
	}
	if err := syscall.Mknod("/dev/zero", syscall.S_IFCHR|0o666, int(unix.Mkdev(1, 5))); err != nil {
		return fmt.Errorf("Error creating /dev/zero: %w\n", err)
	}
	if err := syscall.Mknod("/dev/full", syscall.S_IFCHR|0o666, int(unix.Mkdev(1, 7))); err != nil {
		return fmt.Errorf("Error creating /dev/full: %w\n", err)
	}
	if err := syscall.Mknod("/dev/random", syscall.S_IFCHR|0o666, int(unix.Mkdev(1, 8))); err != nil {
		return fmt.Errorf("Error creating /dev/random: %w\n", err)
	}
	if err := syscall.Mknod("/dev/urandom", syscall.S_IFCHR|0o666, int(unix.Mkdev(1, 9))); err != nil {
		return fmt.Errorf("Error creating /dev/urandom: %w\n", err)
	}
	if err := syscall.Mknod("/dev/tty", syscall.S_IFCHR|0o666, int(unix.Mkdev(5, 0))); err != nil {
		return fmt.Errorf("Error creating /dev/tty: %w\n", err)
	}

	if err := linkFd(); err != nil {
		return fmt.Errorf("Error linking file descriptor: %w\n", err)
	}
	return nil
}

func linkFd() error {
	if err := os.Symlink("/proc/self/fd/0", "/dev/stdin"); err != nil {
		return fmt.Errorf("Error creating /dev/stdin: %w\n", err)
	}
	if err := os.Symlink("/proc/self/fd/1", "/dev/stdout"); err != nil {
		return fmt.Errorf("Error creating /dev/stdout: %w\n", err)
	}
	if err := os.Symlink("/proc/self/fd/2", "/dev/stderr"); err != nil {
		return fmt.Errorf("Error creating /dev/stderr: %w\n", err)
	}
	return nil
}
