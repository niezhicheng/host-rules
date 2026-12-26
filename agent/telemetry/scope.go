package telemetry

import "strings"

// cgroup2MountPoint returns the first cgroup v2 mount, preferring /sys/fs/cgroup.
func cgroup2MountPoint(mounts string) string {
	var fallback string
	for _, line := range strings.Split(mounts, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || fields[2] != "cgroup2" {
			continue
		}
		if fields[1] == "/sys/fs/cgroup" {
			return fields[1]
		}
		if fallback == "" {
			fallback = fields[1]
		}
	}
	return fallback
}

func cgroup2Available(filesystems string) bool {
	for _, line := range strings.Split(filesystems, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[len(fields)-1] == "cgroup2" {
			return true
		}
	}
	return false
}
