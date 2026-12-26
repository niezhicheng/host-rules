package hostrule

import "regexp"

var agentIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// Policy is the snapshot sent to one agent. Filtering is false when the host is in no security group.
type Policy struct {
	Revision   uint64         `json:"revision"`
	Filtering  bool           `json:"filtering"`
	Rules      []SecurityRule `json:"rules"`
	Protection Protection     `json:"protection"`
}

type Report struct {
	Protection       ProtectionReport `json:"protection"`
	Hostname         string           `json:"hostname"`
	Platform         string           `json:"platform"`
	Mode             string           `json:"mode"`
	ObservedRevision *uint64          `json:"observedRevision"`
	AppliedRevision  *uint64          `json:"appliedRevision"`
	Error            string           `json:"error"`
	TelemetryStatus  string           `json:"telemetryStatus"`
	TelemetryDropped uint64           `json:"telemetryDropped"`
	AuditStatus      string           `json:"auditStatus"`
	Audit            AuditPolicy      `json:"audit"`
}

// AuditPolicy is the Linux audit configuration currently loaded on the host.
type AuditPolicy struct {
	Enabled      string   `json:"enabled"`
	Failure      string   `json:"failure"`
	BacklogLimit string   `json:"backlogLimit"`
	Lost         string   `json:"lost"`
	Rules        []string `json:"rules"`
	Truncated    bool     `json:"truncated"`
}

func ValidAgentID(id string) bool {
	return agentIDPattern.MatchString(id)
}
