//go:build !linux

package telemetry

import "hostrules/pkg/hostrule"

func auditStatus() string {
	return ""
}

func auditPolicy() hostrule.AuditPolicy {
	return hostrule.AuditPolicy{}
}
