package telemetry

import "testing"

func TestCgroup2MountPointPrefersUnifiedRoot(t *testing.T) {
	mounts := "tmpfs /sys/fs/cgroup tmpfs ro 0 0\ncgroup /sys/fs/cgroup/memory cgroup rw 0 0\ncgroup2 /run/hostrule/cgroup cgroup2 rw 0 0\ncgroup2 /sys/fs/cgroup cgroup2 rw 0 0\n"
	if got := cgroup2MountPoint(mounts); got != "/sys/fs/cgroup" {
		t.Fatalf("mount point: %s", got)
	}
	if got := cgroup2MountPoint("cgroup2 /run/hostrule/cgroup cgroup2 rw 0 0\n"); got != "/run/hostrule/cgroup" {
		t.Fatalf("fallback mount: %s", got)
	}
	if cgroup2MountPoint("cgroup /sys/fs/cgroup/cpu cgroup rw 0 0\n") != "" {
		t.Fatal("accepted a cgroup v1 mount")
	}
}

func TestCgroup2Available(t *testing.T) {
	if !cgroup2Available("nodev\tcgroup\nnodev\tcgroup2\n") {
		t.Fatal("missed cgroup2")
	}
	if cgroup2Available("nodev\tcgroup\n") {
		t.Fatal("accepted a kernel without cgroup2")
	}
}
