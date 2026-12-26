package hostrule

import "hostrules/server/global"

// Host 已注册的主机。主机只做物理删除，AgentID 可以在删除后重新注册。
type Host struct {
	global.GVA_MODEL
	AgentID         string          `json:"agentId" form:"agentId" gorm:"column:agent_id;size:64;uniqueIndex;not null;comment:Agent ID"`
	ProjectGroupID  uint            `json:"projectGroupId" form:"projectGroupId" gorm:"column:project_group_id;index;not null;default:0;comment:项目组ID，0 为默认分组"`
	Platform        string          `json:"platform" form:"platform" gorm:"column:platform;size:16;not null;comment:linux 或 windows"`
	TokenDigest     string          `json:"-" gorm:"column:token_digest;size:64;not null;default:'';comment:旧版 Agent 令牌摘要，已停用"`
	CertSerial      string          `json:"-" gorm:"column:cert_serial;size:64;index;comment:当前 Agent 证书序列号"`
	CertFingerprint string          `json:"-" gorm:"column:cert_fingerprint;size:64;index;comment:当前 Agent 证书 SHA-256"`
	SecurityGroups  []SecurityGroup `json:"-" gorm:"many2many:hr_host_security_groups;"`
}

func (Host) TableName() string {
	return "hr_hosts"
}

// HostSecurityGroup 主机与安全组的关联
type HostSecurityGroup struct {
	HostID          uint `gorm:"column:host_id;primaryKey"`
	SecurityGroupID uint `gorm:"column:security_group_id;primaryKey;index"`
}

func (HostSecurityGroup) TableName() string {
	return "hr_host_security_groups"
}
