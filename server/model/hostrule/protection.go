package hostrule

import (
	"hostrules/server/global"

	wire "hostrules/pkg/hostrule"
)

// HostProtection 主机的抗攻击（XDP）配置，随主机物理删除
type HostProtection struct {
	global.GVA_MODEL
	HostID          uint `json:"hostId" form:"hostId" gorm:"column:host_id;uniqueIndex;not null;comment:主机ID"`
	wire.Protection `gorm:"embedded"`
}

func (HostProtection) TableName() string {
	return "hr_host_protections"
}
