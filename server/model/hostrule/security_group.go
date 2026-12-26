package hostrule

import (
	"strings"

	"hostrules/server/global"

	wire "hostrules/pkg/hostrule"
)

// SecurityGroup 安全组
type SecurityGroup struct {
	global.GVA_MODEL
	Name        string `json:"name" form:"name" gorm:"column:name;size:64;not null;comment:安全组名称"`
	Description string `json:"description" form:"description" gorm:"column:description;size:1024;not null;default:'';comment:描述"`
	IsDefault   bool   `json:"isDefault" form:"isDefault" gorm:"column:is_default;not null;default:false;comment:系统创建的默认安全组，不能删除"`
}

func (SecurityGroup) TableName() string {
	return "hr_security_groups"
}

func (g *SecurityGroup) Normalize() error {
	g.Name = strings.TrimSpace(g.Name)
	g.Description = strings.TrimSpace(g.Description)
	if n := len([]rune(g.Name)); n < 1 || n > 64 {
		return wire.ValidationError("安全组名称须为 1 到 64 个字符")
	}
	if len([]rune(g.Description)) > 256 {
		return wire.ValidationError("描述最多 256 个字符")
	}
	return nil
}
