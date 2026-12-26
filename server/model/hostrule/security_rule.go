package hostrule

import (
	"hostrules/server/global"

	wire "hostrules/pkg/hostrule"
)

// SecurityRule 安全组规则
type SecurityRule struct {
	global.GVA_MODEL
	SecurityGroupID uint   `json:"securityGroupId" form:"securityGroupId" gorm:"column:security_group_id;index;not null;comment:安全组ID"`
	Direction       string `json:"direction" form:"direction" gorm:"column:direction;size:8;not null;comment:ingress 或 egress"`
	Action          string `json:"action" form:"action" gorm:"column:action;size:8;not null;comment:allow 或 deny"`
	Priority        uint8  `json:"priority" form:"priority" gorm:"column:priority;not null;comment:优先级 1-100，1 最先匹配"`
	Protocol        string `json:"protocol" form:"protocol" gorm:"column:protocol;size:8;not null;comment:all、tcp、udp 或 icmp"`
	PortFrom        uint16 `json:"portFrom" form:"portFrom" gorm:"column:port_from;not null;comment:起始端口"`
	PortTo          uint16 `json:"portTo" form:"portTo" gorm:"column:port_to;not null;comment:结束端口"`
	CIDR            string `json:"cidr" form:"cidr" gorm:"column:cidr;size:43;not null;comment:授权对象"`
	Description     string `json:"description" form:"description" gorm:"column:description;size:1024;not null;default:'';comment:描述"`
}

func (SecurityRule) TableName() string {
	return "hr_security_rules"
}

func (r SecurityRule) Input() wire.SecurityRuleInput {
	return wire.SecurityRuleInput{
		SecurityGroupID: uint64(r.SecurityGroupID), Direction: r.Direction, Action: r.Action, Priority: r.Priority,
		Protocol: r.Protocol, PortFrom: r.PortFrom, PortTo: r.PortTo, CIDR: r.CIDR, Description: r.Description,
	}
}

// Wire converts the rule to the form sent to agents.
func (r SecurityRule) Wire() wire.SecurityRule {
	return wire.SecurityRule{ID: uint64(r.ID), SecurityRuleInput: r.Input()}
}

// Normalize validates the rule and rewrites it in canonical form.
func (r *SecurityRule) Normalize() error {
	input, err := r.Input().Normalize()
	if err != nil {
		return err
	}
	r.Direction, r.Action, r.Priority, r.Protocol = input.Direction, input.Action, input.Priority, input.Protocol
	r.PortFrom, r.PortTo, r.CIDR, r.Description = input.PortFrom, input.PortTo, input.CIDR, input.Description
	return nil
}

// SameMatch reports whether two rules match the same traffic with the same action.
func (r SecurityRule) SameMatch(other SecurityRule) bool {
	a, b := r.Input(), other.Input()
	a.Description, b.Description = "", ""
	return a == b
}
