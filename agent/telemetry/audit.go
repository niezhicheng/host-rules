package telemetry

import (
	"strings"

	"hostrules/pkg/hostrule"
)

// Audit status values reported in the heartbeat.
const (
	AuditMissing = "missing"
	AuditStopped = "stopped"
	AuditRunning = "running"
)

const (
	maxAuditRules      = 64
	maxAuditRuleLength = 400
	maxAuditRuleBytes  = 24 << 10
)

// AuditStatus reports whether the Linux audit daemon is installed and running.
// Non-Linux platforms return an empty status.
func AuditStatus() string {
	return auditStatus()
}

// AuditPolicy reports the audit status and the rules currently loaded on the host.
func AuditPolicy() (string, hostrule.AuditPolicy) {
	return auditStatus(), auditPolicy()
}

func parseAuditStatus(output string) hostrule.AuditPolicy {
	var policy hostrule.AuditPolicy
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "enabled":
			policy.Enabled = fields[1]
		case "failure":
			policy.Failure = fields[1]
		case "backlog_limit":
			policy.BacklogLimit = fields[1]
		case "lost":
			policy.Lost = fields[1]
		}
	}
	return policy
}

func parseAuditRules(output string) ([]string, bool) {
	rules := make([]string, 0)
	total := 0
	truncated := false
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "No rules" {
			continue
		}
		if len(line) > maxAuditRuleLength {
			line = line[:maxAuditRuleLength]
			truncated = true
		}
		if len(rules) == maxAuditRules || total+len(line) > maxAuditRuleBytes {
			return rules, true
		}
		rules = append(rules, line)
		total += len(line)
	}
	return rules, truncated
}
