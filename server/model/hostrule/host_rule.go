package hostrule

import (
	"hostrules/server/global"

	wire "hostrules/pkg/hostrule"
)

// HostRule 主机自定义规则，只对一台主机生效，匹配时先于安全组规则
type HostRule struct {
	global.GVA_MODEL
	HostID      uint   `json:"hostId" form:"hostId" gorm:"column:host_id;index;not null;comment:主机ID"`
	Direction   string `json:"direction" form:"direction" gorm:"column:direction;size:8;not null;comment:ingress 或 egress"`
	Action      string `json:"action" form:"action" gorm:"column:action;size:8;not null;comment:allow 或 deny"`
	Priority    uint8  `json:"priority" form:"priority" gorm:"column:priority;not null;comment:优先级 1-100，1 最先匹配"`
	Protocol    string `json:"protocol" form:"protocol" gorm:"column:protocol;size:8;not null;comment:all、tcp、udp 或 icmp"`
	PortFrom    uint16 `json:"portFrom" form:"portFrom" gorm:"column:port_from;not null;comment:起始端口"`
	PortTo      uint16 `json:"portTo" form:"portTo" gorm:"column:port_to;not null;comment:结束端口"`
	CIDR        string `json:"cidr" form:"cidr" gorm:"column:cidr;size:43;not null;comment:授权对象"`
	Description string `json:"description" form:"description" gorm:"column:description;size:1024;not null;default:'';comment:描述"`
}

func (HostRule) TableName() string {
	return "hr_host_rules"
}

func (r HostRule) Input() wire.SecurityRuleInput {
	return wire.SecurityRuleInput{
		Direction: r.Direction, Action: r.Action, Priority: r.Priority,
		Protocol: r.Protocol, PortFrom: r.PortFrom, PortTo: r.PortTo, CIDR: r.CIDR, Description: r.Description,
	}
}

// Wire converts the rule to the form sent to agents.
func (r HostRule) Wire() wire.SecurityRule {
	return wire.SecurityRule{ID: uint64(r.ID), SecurityRuleInput: r.Input()}
}

// Normalize validates the rule and rewrites it in canonical form.
func (r *HostRule) Normalize() error {
	input, err := r.Input().Normalize()
	if err != nil {
		return err
	}
	r.Direction, r.Action, r.Priority, r.Protocol = input.Direction, input.Action, input.Priority, input.Protocol
	r.PortFrom, r.PortTo, r.CIDR, r.Description = input.PortFrom, input.PortTo, input.CIDR, input.Description
	return nil
}

// SameMatch reports whether two rules match the same traffic with the same action.
func (r HostRule) SameMatch(other HostRule) bool {
	a, b := r.Input(), other.Input()
	a.Description, b.Description = "", ""
	return a == b
}

// SecurityRule presents the rule in the shape of a security group rule for merged views.
func (r HostRule) SecurityRule() SecurityRule {
	return SecurityRule{
		GVA_MODEL: r.GVA_MODEL, Direction: r.Direction, Action: r.Action, Priority: r.Priority,
		Protocol: r.Protocol, PortFrom: r.PortFrom, PortTo: r.PortTo, CIDR: r.CIDR, Description: r.Description,
	}
}
