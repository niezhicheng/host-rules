package response

import "time"

type FlowRecord struct {
	ID             uint64    `json:"ID"`
	AgentID        string    `json:"agentId"`
	ProjectGroupID uint      `json:"projectGroupId"`
	Time           time.Time `json:"time"`
	Direction      string    `json:"direction"`
	Outcome        string    `json:"outcome"`
	Protocol       string    `json:"protocol"`
	LocalAddress   string    `json:"localAddress"`
	LocalPort      uint32    `json:"localPort"`
	RemoteAddress  string    `json:"remoteAddress"`
	RemotePort     uint32    `json:"remotePort"`
	Application    string    `json:"application,omitempty"`
}

// FlowPage 连接记录增量页。Reset 表示游标已过期，List 从仍保留的最早记录开始。
type FlowPage struct {
	Cursor uint64       `json:"cursor"`
	List   []FlowRecord `json:"list"`
	Reset  bool         `json:"reset"`
}

type AuditRecord struct {
	ID         uint64    `json:"ID"`
	AgentID    string    `json:"agentId"`
	Time       time.Time `json:"time"`
	Serial     uint64    `json:"serial"`
	Type       string    `json:"type"`
	Result     string    `json:"result,omitempty"`
	Account    string    `json:"account,omitempty"`
	Address    string    `json:"address,omitempty"`
	Executable string    `json:"executable,omitempty"`
	Summary    string    `json:"summary,omitempty"`
}

type AuditPage struct {
	Cursor uint64        `json:"cursor"`
	List   []AuditRecord `json:"list"`
	Reset  bool          `json:"reset"`
}

type TopologyNode struct {
	TelemetryStatus string `json:"telemetryStatus,omitempty"`
	AuditStatus     string `json:"auditStatus,omitempty"`
	ID              string `json:"id"`
	Label           string `json:"label"`
	Kind            string `json:"kind"`
	AgentID         string `json:"agentId,omitempty"`
	HostID          uint   `json:"hostId,omitempty"`
	Address         string `json:"address,omitempty"`
	Online          bool   `json:"online"`
	Records         int    `json:"records"`
}

type TopologyLink struct {
	Source  string `json:"source"`
	Target  string `json:"target"`
	Records int    `json:"records"`
	Blocked int    `json:"blocked"`
}

type TopologySummary struct {
	Hosts    int `json:"hosts"`
	Online   int `json:"online"`
	Inbound  int `json:"inbound"`
	Outbound int `json:"outbound"`
	Blocked  int `json:"blocked"`
}

type Topology struct {
	GeneratedAt time.Time       `json:"generatedAt"`
	Summary     TopologySummary `json:"summary"`
	Nodes       []TopologyNode  `json:"nodes"`
	Links       []TopologyLink  `json:"links"`
	Latest      []FlowRecord    `json:"latest"`
	Truncated   bool            `json:"truncated"`
}
