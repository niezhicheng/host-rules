package telemetry

import (
	"runtime"
	"testing"
)

func TestAuditStatusOnNonLinuxIsEmpty(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Linux reports auditd status")
	}
	if status := AuditStatus(); status != "" {
		t.Fatalf("audit status = %q", status)
	}
}
