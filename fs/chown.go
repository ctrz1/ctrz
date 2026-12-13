package fs

import (
	"os"
	"path/filepath"
)

func Chown(path string, uid int) error {
	if err := os.Chown(filepath.Dir(path), uid, uid); err != nil {
		return err
	}
	if err := os.Chown(filepath.Join(path, "app"), uid, uid); err != nil {
		return err
	}
	
	_ = os.Chown(filepath.Join(path, "app", "bin"), uid, uid)

	if err := os.Chown(filepath.Join(path, "bin"), uid, uid); err != nil {
		return err
	}
	return os.Chown(path, uid, uid)
}
