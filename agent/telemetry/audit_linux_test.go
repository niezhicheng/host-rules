//go:build linux

package telemetry

import "testing"

func TestAuditStatusReportsInstalledDaemon(t *testing.T) {
	status := AuditStatus()
	switch status {
	case AuditMissing, AuditStopped, AuditRunning:
	default:
		t.Fatalf("audit status = %q", status)
	}
	if !auditdInstalled() && status != AuditMissing {
		t.Fatalf("missing auditd reported as %q", status)
	}
}
