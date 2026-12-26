package response

import (
	"time"

	"hostrules/server/model/hostrule"

	wire "hostrules/pkg/hostrule"
)

// HostResponse 主机注册信息加上 Agent 最近一次心跳上报的状态
type HostResponse struct {
	hostrule.Host
	SecurityGroupIDs []uint                `json:"securityGroupIds"`
	LastSeen         *time.Time            `json:"lastSeen"`
	Transport        string                `json:"transport"`
	Hostname         string                `json:"hostname"`
	TelemetryStatus  string                `json:"telemetryStatus"`
	TelemetryDropped uint64                `json:"telemetryDropped"`
	AuditStatus      string                `json:"auditStatus"`
	Audit            wire.AuditPolicy      `json:"audit"`
	Protection       wire.ProtectionReport `json:"protection"`
}

// Enrollment 注册结果。主机证书在安装时签发。
type Enrollment struct {
	hostrule.Host
}

// HostIdentity 一次签发给主机的客户端证书和私钥，只在安装时返回。
type HostIdentity struct {
	AgentID     string `json:"agentId"`
	Certificate string `json:"certificate"` // base64 编码的 PEM
	Key         string `json:"key"`         // base64 编码的 PEM
	CA          string `json:"ca"`          // base64 编码的控制面 CA
}

type AgentCertificate struct {
	CA string `json:"ca"` // base64 编码的 PEM
}
