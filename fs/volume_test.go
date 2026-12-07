//go:build linux

package fs

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// call is one recorded invocation of the fake controller.
type call struct {
	op        string
	source    string
	target    string
	flags     uintptr
	recursive bool
}

type fakeController struct {
	calls []call

	bindErr    error
	roErr      error
	unmountErr error
}

func (f *fakeController) bindMount(source, target string, flags uintptr) error {
	f.calls = append(f.calls, call{op: "bind", source: source, target: target, flags: flags})
	return f.bindErr
}

func (f *fakeController) setReadOnly(target string, recursive bool) error {
	f.calls = append(f.calls, call{op: "readonly", target: target, recursive: recursive})
	return f.roErr
}

func (f *fakeController) unmount(target string) error {
	f.calls = append(f.calls, call{op: "unmount", target: target})
	return f.unmountErr
}

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func assertNoCalls(t *testing.T, f *fakeController) {
	t.Helper()
	if len(f.calls) != 0 {
		t.Errorf("expected no kernel calls, got %+v", f.calls)
	}
}

func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("expected %s to stay empty, found %d entries", dir, len(entries))
	}
}

func TestParseVolumes(t *testing.T) {
	tests := []struct {
		name    string
		input   []string
		want    []volume
		wantErr bool
	}{
		{
			name:  "host and container path",
			input: []string{"/var/lib/app/config:/app/config"},
			want:  []volume{{hostPath: "/var/lib/app/config", containerPath: "/app/config"}},
		},
		{
			name:  "explicit read-write",
			input: []string{"/var/lib/app/config:/app/config:rw"},
			want:  []volume{{hostPath: "/var/lib/app/config", containerPath: "/app/config"}},
		},
		{
			name:  "read only",
			input: []string{"/var/lib/app/config:/app/config:ro"},
			want:  []volume{{hostPath: "/var/lib/app/config", containerPath: "/app/config", readOnly: true}},
		},
		{
			name:  "multiple volumes keep their order",
			input: []string{"/a:/x", "/b:/y:ro", "/c:/z:rw"},
			want: []volume{
				{hostPath: "/a", containerPath: "/x"},
				{hostPath: "/b", containerPath: "/y", readOnly: true},
				{hostPath: "/c", containerPath: "/z"},
			},
		},
		{
			name:  "no volumes",
			input: nil,
			want:  nil,
		},
		{
			name:    "unknown mode",
			input:   []string{"/var/lib/app/config:/app/config:/wrong"},
			wantErr: true,
		},
		{
			name:    "octal permission instead of mode",
			input:   []string{"/var/lib/app/config:/app/config:0o755"},
			wantErr: true,
		},
		{
			name:    "empty definition",
			input:   []string{""},
			wantErr: true,
		},
		{
			name:    "host path only",
			input:   []string{"/var/lib/app/config"},
			wantErr: true,
		},
		{
			name:    "too many fields",
			input:   []string{"/a:/b:ro:extra"},
			wantErr: true,
		},
		{
			name:    "valid entry followed by invalid one returns nothing",
			input:   []string{"/a:/b", "nope"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseVolumes(tt.input)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMountVolume(t *testing.T) {
	tests := []struct {
		name         string
		sourceIsFile bool
		readOnly     bool
	}{
		{"directory read-write", false, false},
		{"directory read-only", false, true},
		{"file read-write", true, false},
		{"file read-only", true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootfs := t.TempDir()
			source := t.TempDir()
			if tt.sourceIsFile {
				source = writeFile(t, filepath.Join(source, "conf"), "data")
			}

			f := &fakeController{}
			vol := volume{hostPath: source, containerPath: "/app/data", readOnly: tt.readOnly}
			if err := mount(f, vol, rootfs); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			target := filepath.Join(rootfs, "app", "data")

			wantFlags := uintptr(unix.MS_BIND)
			if !tt.sourceIsFile {
				wantFlags |= unix.MS_REC
			}
			want := []call{{op: "bind", source: source, target: target, flags: wantFlags}}
			if tt.readOnly {
				want = append(want, call{op: "readonly", target: target, recursive: !tt.sourceIsFile})
			}
			if !slices.Equal(f.calls, want) {
				t.Errorf("calls = %+v\nwant    %+v", f.calls, want)
			}

			info, err := os.Lstat(target)
			if err != nil {
				t.Fatalf("mount point not created: %v", err)
			}
			if tt.sourceIsFile && !info.Mode().IsRegular() {
				t.Errorf("mount point is %v, want a regular file", info.Mode())
			}
			if !tt.sourceIsFile && !info.IsDir() {
				t.Errorf("mount point is %v, want a directory", info.Mode())
			}
		})
	}
}

func TestMountVolume_TargetStaysInsideRootfs(t *testing.T) {
	tests := []struct {
		containerPath string
		want          string // relative to rootfs
	}{
		{"/app/config", "app/config"},
		{"app/config", "app/config"},
		{"/app//config/", "app/config"},
		{"/./app/config", "app/config"},
		{"/app/../data", "data"},
		{"/../../etc/passwd", "etc/passwd"},
		{"../../../../tmp/x", "tmp/x"},
	}

	for _, tt := range tests {
		t.Run(tt.containerPath, func(t *testing.T) {
			rootfs := t.TempDir()
			f := &fakeController{}
			vol := volume{hostPath: t.TempDir(), containerPath: tt.containerPath}

			if err := mount(f, vol, rootfs); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(f.calls) != 1 {
				t.Fatalf("calls = %+v, want exactly one bind", f.calls)
			}
			if want := filepath.Join(rootfs, tt.want); f.calls[0].target != want {
				t.Errorf("target = %q, want %q", f.calls[0].target, want)
			}
		})
	}
}

func TestMountVolume_RejectsContainerRoot(t *testing.T) {
	for _, containerPath := range []string{"", "/", "//", ".", "/.", "..", "/..", "/../..", "/a/.."} {
		t.Run(containerPath, func(t *testing.T) {
			rootfs := t.TempDir()
			f := &fakeController{}
			vol := volume{hostPath: t.TempDir(), containerPath: containerPath}

			if err := mount(f, vol, rootfs); err == nil {
				t.Fatal("expected error, got nil")
			}
			assertNoCalls(t, f)
			assertEmptyDir(t, rootfs)
		})
	}
}

func TestMountVolume_RejectsInvalidSource(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, dir string) string
	}{
		{"missing", func(t *testing.T, dir string) string {
			return filepath.Join(dir, "does-not-exist")
		}},
		{"symlink to a directory", func(t *testing.T, dir string) string {
			link := filepath.Join(dir, "link")
			if err := os.Symlink(mkdir(t, filepath.Join(dir, "real")), link); err != nil {
				t.Fatal(err)
			}
			return link
		}},
		{"fifo", func(t *testing.T, dir string) string {
			p := filepath.Join(dir, "fifo")
			if err := syscall.Mkfifo(p, 0o600); err != nil {
				t.Fatal(err)
			}
			return p
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootfs := t.TempDir()
			f := &fakeController{}
			vol := volume{hostPath: tt.setup(t, t.TempDir()), containerPath: "/data"}

			if err := mount(f, vol, rootfs); err == nil {
				t.Fatal("expected error, got nil")
			}
			assertNoCalls(t, f)
			assertEmptyDir(t, rootfs)
		})
	}
}

func TestMountVolume_MissingSourceWrapsError(t *testing.T) {
	vol := volume{hostPath: filepath.Join(t.TempDir(), "nope"), containerPath: "/data"}

	err := mount(&fakeController{}, vol, t.TempDir())

	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("error %v does not wrap os.ErrNotExist", err)
	}
}

func TestMountVolume_MountpointConflicts(t *testing.T) {
	tests := []struct {
		name          string
		setup         func(t *testing.T, rootfs string)
		sourceIsFile  bool
		containerPath string
	}{
		{
			name:          "file onto an existing directory",
			setup:         func(t *testing.T, rootfs string) { mkdir(t, filepath.Join(rootfs, "app")) },
			sourceIsFile:  true,
			containerPath: "/app",
		},
		{
			name:          "directory onto an existing file",
			setup:         func(t *testing.T, rootfs string) { writeFile(t, filepath.Join(rootfs, "app"), "") },
			containerPath: "/app",
		},
		{
			name:          "parent is a file (directory volume)",
			setup:         func(t *testing.T, rootfs string) { writeFile(t, filepath.Join(rootfs, "app"), "") },
			containerPath: "/app/data",
		},
		{
			name:          "parent is a file (file volume)",
			setup:         func(t *testing.T, rootfs string) { writeFile(t, filepath.Join(rootfs, "app"), "") },
			sourceIsFile:  true,
			containerPath: "/app/data",
		},
		{
			name: "file onto a dangling symlink is not followed",
			setup: func(t *testing.T, rootfs string) {
				if err := os.Symlink(filepath.Join(rootfs, "elsewhere"), filepath.Join(rootfs, "conf")); err != nil {
					t.Fatal(err)
				}
			},
			sourceIsFile:  true,
			containerPath: "/conf",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootfs := t.TempDir()
			tt.setup(t, rootfs)

			source := t.TempDir()
			if tt.sourceIsFile {
				source = writeFile(t, filepath.Join(source, "conf"), "data")
			}

			f := &fakeController{}
			if err := mount(f, volume{hostPath: source, containerPath: tt.containerPath}, rootfs); err == nil {
				t.Fatal("expected error, got nil")
			}
			assertNoCalls(t, f)
		})
	}
}

func TestMountVolume_ReusesExistingMountpoint(t *testing.T) {
	t.Run("directory keeps its content", func(t *testing.T) {
		rootfs := t.TempDir()
		keep := writeFile(t, filepath.Join(rootfs, "app", "keep"), "old")
		source := t.TempDir()

		f := &fakeController{}
		if err := mount(f, volume{hostPath: source, containerPath: "/app"}, rootfs); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if got, err := os.ReadFile(keep); err != nil || string(got) != "old" {
			t.Errorf("existing content changed: %q, %v", got, err)
		}
		if len(f.calls) != 1 {
			t.Errorf("calls = %+v, want one bind", f.calls)
		}
	})

	t.Run("file is not truncated", func(t *testing.T) {
		rootfs := t.TempDir()
		existing := writeFile(t, filepath.Join(rootfs, "app.conf"), "old")
		source := writeFile(t, filepath.Join(t.TempDir(), "conf"), "new")

		f := &fakeController{}
		if err := mount(f, volume{hostPath: source, containerPath: "/app.conf"}, rootfs); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if got, err := os.ReadFile(existing); err != nil || string(got) != "old" {
			t.Errorf("existing file changed: %q, %v", got, err)
		}
	})
}

func TestMountVolume_BindFailure(t *testing.T) {
	boom := errors.New("boom")
	f := &fakeController{bindErr: boom}
	vol := volume{hostPath: t.TempDir(), containerPath: "/data", readOnly: true}

	err := mount(f, vol, t.TempDir())

	if !errors.Is(err, boom) {
		t.Fatalf("error %v does not wrap the bind error", err)
	}
	// Nothing is mounted, so there is nothing to make read-only or to undo.
	if len(f.calls) != 1 || f.calls[0].op != "bind" {
		t.Errorf("calls = %+v, want only the failed bind", f.calls)
	}
}

func TestMountVolume_ReadOnlyFailureUnmounts(t *testing.T) {
	roErr := errors.New("mount_setattr failed")
	unmountErr := errors.New("umount failed")

	tests := []struct {
		name       string
		unmountErr error
	}{
		{"unmount succeeds", nil},
		{"unmount fails as well", unmountErr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rootfs := t.TempDir()
			f := &fakeController{roErr: roErr, unmountErr: tt.unmountErr}
			vol := volume{hostPath: t.TempDir(), containerPath: "/data", readOnly: true}

			err := mount(f, vol, rootfs)

			if !errors.Is(err, roErr) {
				t.Errorf("error %v lost the read-only error", err)
			}
			if tt.unmountErr != nil && !errors.Is(err, tt.unmountErr) {
				t.Errorf("error %v lost the unmount error", err)
			}
			if tt.unmountErr == nil && strings.Contains(err.Error(), "unmounting") {
				t.Errorf("error %q mentions an unmount failure that did not happen", err)
			}

			// A volume that was requested read-only must never stay mounted writable.
			target := filepath.Join(rootfs, "data")
			wantOps := []string{"bind", "readonly", "unmount"}
			var gotOps []string
			for _, c := range f.calls {
				gotOps = append(gotOps, c.op)
			}
			if !slices.Equal(gotOps, wantOps) {
				t.Fatalf("ops = %v, want %v", gotOps, wantOps)
			}
			if f.calls[2].target != target {
				t.Errorf("unmounted %q, want %q", f.calls[2].target, target)
			}
		})
	}
}

func TestMountVolumes(t *testing.T) {
	t.Run("no volumes", func(t *testing.T) {
		f := &fakeController{}

		if err := mountVolumes(f, nil, t.TempDir()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		assertNoCalls(t, f)
	})

	t.Run("mounts in the given order", func(t *testing.T) {
		rootfs := t.TempDir()
		dir := t.TempDir()
		file := writeFile(t, filepath.Join(t.TempDir(), "conf"), "x")

		f := &fakeController{}
		err := mountVolumes(f, []string{dir + ":/first", file + ":/second:ro"}, rootfs)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		want := []call{
			{op: "bind", source: dir, target: filepath.Join(rootfs, "first"), flags: unix.MS_BIND | unix.MS_REC},
			{op: "bind", source: file, target: filepath.Join(rootfs, "second"), flags: unix.MS_BIND},
			{op: "readonly", target: filepath.Join(rootfs, "second")},
		}
		if !slices.Equal(f.calls, want) {
			t.Errorf("calls = %+v\nwant    %+v", f.calls, want)
		}
	})

	t.Run("stops at the first failing volume", func(t *testing.T) {
		rootfs := t.TempDir()
		first, third := t.TempDir(), t.TempDir()
		missing := filepath.Join(t.TempDir(), "missing")

		f := &fakeController{}
		err := mountVolumes(f, []string{first + ":/one", missing + ":/two", third + ":/three"}, rootfs)

		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if len(f.calls) != 1 || f.calls[0].source != first {
			t.Errorf("calls = %+v, want only the first volume", f.calls)
		}
	})

	t.Run("invalid definition mounts nothing", func(t *testing.T) {
		rootfs := t.TempDir()
		f := &fakeController{}

		err := mountVolumes(f, []string{t.TempDir() + ":/ok", "not-a-volume"}, rootfs)

		if err == nil {
			t.Fatal("expected error, got nil")
		}
		assertNoCalls(t, f)
		assertEmptyDir(t, rootfs)
	})
}

func TestWrapUnmountError(t *testing.T) {
	if err := wrapUnmountError(nil); err != nil {
		t.Errorf("wrapUnmountError(nil) = %v, want nil", err)
	}

	cause := errors.New("busy")
	if err := wrapUnmountError(cause); !errors.Is(err, cause) {
		t.Errorf("wrapUnmountError(%v) = %v, want it to wrap the cause", cause, err)
	}
}

// TODO: implement openat2(RESOLVE_IN_ROOT) or filepath-securejoin.
func TestMountVolume_DoesNotFollowRootfsSymlinks(t *testing.T) {
	t.Skip("known issue: symlinks inside rootfs are followed")

	rootfs, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(rootfs, "escape")); err != nil {
		t.Fatal(err)
	}

	f := &fakeController{}
	_ = mount(f, volume{hostPath: t.TempDir(), containerPath: "/escape/data"}, rootfs)

	assertEmptyDir(t, outside)

	realRoot, err := filepath.EvalSymlinks(rootfs)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		resolved, err := filepath.EvalSymlinks(c.target)
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(realRoot, resolved); err != nil || strings.HasPrefix(rel, "..") {
			t.Errorf("%s %q resolves to %q, outside rootfs %q", c.op, c.target, resolved, realRoot)
		}
	}
}
