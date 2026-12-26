package hostrule

// PolicyRevision 策略版本号，只有一行。规则、安全组关联或抗攻击配置变更时加一，Agent 据此判断是否需要重新应用。
type PolicyRevision struct {
	ID       uint   `gorm:"primarykey"`
	Revision uint64 `gorm:"column:revision;not null"`
}

func (PolicyRevision) TableName() string {
	return "hr_policy_revisions"
}
