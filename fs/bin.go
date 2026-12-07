package fs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func InjectBinary(src, dest string) (path string, err error) {
	if getUtils()[src] {
		return fmt.Sprintf("/bin/%s", src), nil
	}
	zip := filepath.Base(src)
	_, isZip := strings.CutSuffix(zip, ".tar.gz")
	if isZip {
		data, err := os.ReadFile(src)
		if err != nil {
			return "", fmt.Errorf("Error reading zip archive: %v", err)
		}
		if err := extractTarGz(data, dest); err != nil {
			return "", err
		}
		return "", nil
	}

	if err := copyFile(src, filepath.Join(dest, "bin"), 0o700); err != nil {
		return "", err
	}

	return "/app/bin", nil
}

func copyFile(src, dest string, perm os.FileMode) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, in.Close())
	}()

	if err := os.MkdirAll(filepath.Dir(dest), perm); err != nil {
		return err
	}

	info, err := in.Stat()
	if err != nil {
		return err
	}

	out, err := os.OpenFile(
		dest,
		os.O_CREATE|os.O_WRONLY|os.O_TRUNC,
		info.Mode(),
	)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, out.Close())
	}()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}

	return out.Sync()
}

/**
func copyDir(src, dest string, perm os.FileMode) error {
	dir, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf("Error reading directory %q: %w\n", src, err)
	}

	if err := os.MkdirAll(dest, perm); err != nil {
		return err
	}

	for _, d := range dir {
		if d.IsDir() {
			if err := copyDir(filepath.Join(src, d.Name()), filepath.Join(dest, d.Name()), d.Type().Perm()); err != nil {
				return fmt.Errorf("Error copying directory %q: %w\n", filepath.Join(src, d.Name()), err)
			}
			continue
		}

		if err := copyFile(filepath.Join(src, d.Name()), filepath.Join(dest, d.Name()), d.Type().Perm()); err != nil {
			return fmt.Errorf("Error copying directory %q: %w\n", filepath.Join(src, d.Name()), err)
		}
	}
	return nil
}
	**/
