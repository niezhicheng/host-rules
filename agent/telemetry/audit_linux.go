//go:build linux

package telemetry

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"hostrules/pkg/hostrule"
)

func auditStatus() string {
	if !auditdInstalled() {
		return AuditMissing
	}
	if auditdRunning() {
		return AuditRunning
	}
	return AuditStopped
}

func auditPolicy() hostrule.AuditPolicy {
	if auditStatus() == AuditMissing {
		return hostrule.AuditPolicy{Rules: []string{}}
	}
	policy := parseAuditStatus(auditctl("-s"))
	policy.Rules, policy.Truncated = parseAuditRules(auditctl("-l"))
	if policy.Rules == nil {
		policy.Rules = []string{}
	}
	return policy
}

func auditctl(arg string) string {
	path := auditctlPath()
	if path == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, arg).CombinedOutput()
	if err != nil {
		return ""
	}
	return string(output)
}

func auditctlPath() string {
	for _, path := range []string{"/sbin/auditctl", "/usr/sbin/auditctl"} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	path, err := exec.LookPath("auditctl")
	if err != nil {
		return ""
	}
	return path
}

func auditdInstalled() bool {
	for _, path := range []string{"/sbin/auditd", "/usr/sbin/auditd"} {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return true
		}
	}
	_, err := exec.LookPath("auditd")
	return err == nil
}

func auditdRunning() bool {
	for _, path := range []string{"/run/auditd.pid", "/var/run/auditd.pid"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		pid := strings.TrimSpace(string(data))
		if pid == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join("/proc", pid)); err == nil {
			return true
		}
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		comm, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "comm"))
		if err == nil && strings.TrimSpace(string(comm)) == "auditd" {
			return true
		}
	}
	return false
}
