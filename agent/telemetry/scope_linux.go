//go:build linux

package telemetry

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

const autoCgroupMount = "/run/hostrule/cgroup"

// resolveCaptureScope uses the configured cgroup when present. Otherwise it finds
// a mounted cgroup v2 tree, or mounts one when the kernel supports cgroup2.
func resolveCaptureScope(configured string) (string, error) {
	if configured != "" {
		return configured, nil
	}
	if path := currentCgroup2Mount(); path != "" {
		return path, nil
	}
	filesystems, err := os.ReadFile("/proc/filesystems")
	if err != nil {
		return "", err
	}
	if !cgroup2Available(string(filesystems)) {
		return "", errUnsupported
	}
	if err := os.MkdirAll(autoCgroupMount, 0755); err != nil {
		return "", err
	}
	if err := unix.Mount("none", autoCgroupMount, "cgroup2", 0, ""); err != nil && !errors.Is(err, unix.EBUSY) {
		if path := currentCgroup2Mount(); path != "" {
			return path, nil
		}
		return "", fmt.Errorf("mount cgroup v2: %w", err)
	}
	if path := currentCgroup2Mount(); path != "" {
		return path, nil
	}
	return "", errors.New("cgroup v2 mount is unavailable")
}

func currentCgroup2Mount() string {
	mounts, err := os.ReadFile("/proc/mounts")
	if err != nil {
		return ""
	}
	return cgroup2MountPoint(string(mounts))
}
