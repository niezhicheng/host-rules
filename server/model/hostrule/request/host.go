package request

import "hostrules/server/model/common/request"

type HostSearch struct {
	request.PageInfo
	ProjectGroupID  *uint `json:"projectGroupId" form:"projectGroupId"`   // 0 表示默认分组
	SecurityGroupID *uint `json:"securityGroupId" form:"securityGroupId"` // 只看加入该安全组的主机
}

type RegisterHost struct {
	AgentID        string `json:"agentId" binding:"required,max=64"`
	ProjectGroupID uint   `json:"projectGroupId"`
	Platform       string `json:"platform" binding:"required,oneof=linux windows"`
}

type MoveHost struct {
	ID             uint `json:"ID" binding:"required"`
	ProjectGroupID uint `json:"projectGroupId"`
}

type SetHostSecurityGroups struct {
	ID               uint   `json:"ID" binding:"required"`
	SecurityGroupIDs []uint `json:"securityGroupIds" binding:"max=16"`
}

type InstallLinux struct {
	AgentID      string `json:"agentId" binding:"required,max=64"`
	Host         string `json:"host" binding:"required,max=253"`
	Port         uint16 `json:"port" binding:"required"`
	User         string `json:"user" binding:"required,max=64"`
	Password     string `json:"password" binding:"required,max=512"`
	Fingerprint  string `json:"fingerprint" binding:"max=60"`
	Server       string `json:"server" binding:"required,max=300"`
	Mode         string `json:"mode" binding:"omitempty,oneof=preview enforce"`
	Cgroup       string `json:"cgroup" binding:"max=256"`
	XDPInterface string `json:"xdpInterface" binding:"max=15"`
}

type IssueHostIdentity struct {
	AgentID string `json:"agentId" binding:"required,max=64"`
}
