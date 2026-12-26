package hostrule

import "hostrules/server/global"

// ProjectGroup 项目组
type ProjectGroup struct {
	global.GVA_MODEL
	Name string `json:"name" form:"name" gorm:"column:name;size:80;not null;comment:项目组名称"`
}

func (ProjectGroup) TableName() string {
	return "hr_project_groups"
}
