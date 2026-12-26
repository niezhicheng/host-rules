package telemetry

import "testing"

func TestParseAuditStatusAndRules(t *testing.T) {
	policy := parseAuditStatus("enabled 1\nfailure 1\npid 910\nbacklog_limit 8192\nlost 0\n")
	if policy.Enabled != "1" || policy.Failure != "1" || policy.BacklogLimit != "8192" || policy.Lost != "0" {
		t.Fatalf("status = %+v", policy)
	}
	rules, truncated := parseAuditRules("No rules\n")
	if truncated || len(rules) != 0 {
		t.Fatalf("empty rules = %v truncated=%v", rules, truncated)
	}
	rules, truncated = parseAuditRules("-w /etc/passwd -p wa -k passwd\n-a always,exit -S open\n")
	if truncated || len(rules) != 2 || rules[0] != "-w /etc/passwd -p wa -k passwd" {
		t.Fatalf("rules = %v truncated=%v", rules, truncated)
	}
}
