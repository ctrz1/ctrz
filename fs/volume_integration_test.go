//go:build linux && integration

package fs

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func isolatedMountNamespace(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}

	runtime.LockOSThread()

	if err := unix.Unshare(unix.CLONE_NEWNS); err != nil {
		t.Skipf("Error creating a mount namespace: %v", err)
	}
	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		t.Fatalf("Error making mounts private: %v", err)
	}
}

func mountForTest(t *testing.T, spec, rootfs, rel string) {
	t.Helper()
	if err := mountVolumes(sysController{}, []string{spec}, rootfs); err != nil {
		t.Fatalf("Error mounting %q: %v", spec, err)
	}
	target := filepath.Join(rootfs, rel)
	t.Cleanup(func() { _ = unix.Unmount(target, unix.MNT_DETACH) })
}

func assertReadOnly(t *testing.T, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE, 0o644)
	if err == nil {
		f.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Errorf("Error opening %s for writing: error = %v, want EROFS", path, err)
	}
}

func TestMountVolumes_Integration_DirectoryReadWrite(t *testing.T) {
	isolatedMountNamespace(t)
	rootfs, host := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(host, "hello"), "world")

	mountForTest(t, host+":/data", rootfs, "data")

	if got, err := os.ReadFile(filepath.Join(rootfs, "data", "hello")); err != nil || string(got) != "world" {
		t.Errorf("Error reading through the mount: %q, %v", got, err)
	}

	writeFile(t, filepath.Join(rootfs, "data", "created"), "from container")
	if got, err := os.ReadFile(filepath.Join(host, "created")); err != nil || string(got) != "from container" {
		t.Errorf("Write did not reach the host: %q, %v", got, err)
	}
}

func TestMountVolumes_Integration_DirectoryReadOnly(t *testing.T) {
	isolatedMountNamespace(t)
	rootfs, host := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(host, "hello"), "world")

	// A mount below the volume must become read-only too (AT_RECURSIVE),
	// otherwise it is a writable back door into the host.
	sub := mkdir(t, filepath.Join(host, "sub"))
	if err := unix.Mount("tmpfs", sub, "tmpfs", 0, ""); err != nil {
		t.Fatalf("Error mounting tmpfs: %v", err)
	}
	t.Cleanup(func() { _ = unix.Unmount(sub, unix.MNT_DETACH) })

	mountForTest(t, host+":/data:ro", rootfs, "data")

	if got, err := os.ReadFile(filepath.Join(rootfs, "data", "hello")); err != nil || string(got) != "world" {
		t.Errorf("Error reading through the mount: %q, %v", got, err)
	}
	assertReadOnly(t, filepath.Join(rootfs, "data", "new"))
	assertReadOnly(t, filepath.Join(rootfs, "data", "sub", "new"))

	// Read-only applies to the bind mount only, not to the source.
	writeFile(t, filepath.Join(host, "still-writable"), "yes")
}

func TestMountVolumes_Integration_FileReadOnly(t *testing.T) {
	isolatedMountNamespace(t)
	rootfs := t.TempDir()
	host := writeFile(t, filepath.Join(t.TempDir(), "app.conf"), "key=value")

	mountForTest(t, host+":/etc/app.conf:ro", rootfs, "etc/app.conf")

	target := filepath.Join(rootfs, "etc", "app.conf")
	if got, err := os.ReadFile(target); err != nil || string(got) != "key=value" {
		t.Errorf("Error reading through the mount: %q, %v", got, err)
	}
	assertReadOnly(t, target)

	writeFile(t, host, "changed on host")
	if got, err := os.ReadFile(target); err != nil || string(got) != "changed on host" {
		t.Errorf("Host change not visible through the mount: %q, %v", got, err)
	}
}
