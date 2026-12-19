package utils

import (
	"log/slog"
	"os"
)

func Resolv(path string) string {
	if path == "" {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		slog.Warn("Error reading resolv.conf file at", "path", path, "error", err)
		slog.Warn("Reverting to default resolv.conf file - using nameserver 8.8.8.8")
		return ""
	}

	return string(b)
}
