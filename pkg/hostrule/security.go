package hostrule

import (
	"cmp"
	"net/netip"
	"slices"
	"strings"
)

// MaxRulesPerDirection bounds the merged rules a host enforces in each direction.
const MaxRulesPerDirection = 256

const (
	Ingress = "ingress"
	Egress  = "egress"

	Allow = "allow"
	Deny  = "deny"

	ProtocolAll  = "all"
	ProtocolTCP  = "tcp"
	ProtocolUDP  = "udp"
	ProtocolICMP = "icmp"
)

// ValidationError reports input the administrator can correct.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

func invalid(message string) error { return ValidationError(message) }

type SecurityRuleInput struct {
	SecurityGroupID uint64 `json:"securityGroupId"`
	Direction       string `json:"direction"`
	Action          string `json:"action"`
	Priority        uint8  `json:"priority"`
	Protocol        string `json:"protocol"`
	PortFrom        uint16 `json:"portFrom"`
	PortTo          uint16 `json:"portTo"`
	CIDR            string `json:"cidr"`
	Description     string `json:"description"`
}

type SecurityRule struct {
	ID uint64 `json:"id"`
	SecurityRuleInput
}

// Normalize validates a rule. TCP and UDP need a port range; ALL and ICMP carry no ports.
func (r SecurityRuleInput) Normalize() (SecurityRuleInput, error) {
	r.Description = strings.TrimSpace(r.Description)
	if r.Direction != Ingress && r.Direction != Egress {
		return r, invalid("规则方向须为入方向或出方向")
	}
	if r.Action != Allow && r.Action != Deny {
		return r, invalid("授权策略须为允许或拒绝")
	}
	if r.Priority < 1 || r.Priority > 100 {
		return r, invalid("优先级须为 1 到 100")
	}
	switch r.Protocol {
	case ProtocolTCP, ProtocolUDP:
		if r.PortFrom == 0 || r.PortTo < r.PortFrom {
			return r, invalid("端口范围须在 1 到 65535 之间，且起始端口不大于结束端口")
		}
	case ProtocolAll, ProtocolICMP:
		r.PortFrom, r.PortTo = 0, 0
	default:
		return r, invalid("协议须为全部、TCP、UDP 或 ICMP")
	}
	prefix, err := netip.ParsePrefix(strings.TrimSpace(r.CIDR))
	if err != nil {
		address, addrErr := netip.ParseAddr(strings.TrimSpace(r.CIDR))
		if addrErr != nil {
			return r, invalid("授权对象须为 IPv4 或 IPv6 地址段，例如 192.168.0.0/16")
		}
		prefix = netip.PrefixFrom(address, address.BitLen())
	}
	if prefix.Addr().Is4In6() {
		return r, invalid("请直接填写 IPv4 地址段")
	}
	r.CIDR = prefix.Masked().String()
	if len([]rune(r.Description)) > 256 {
		return r, invalid("描述最多 256 个字符")
	}
	return r, nil
}

// SortSecurityRules orders rules the way they are evaluated: priority 1 first, deny before allow at equal priority.
func SortSecurityRules(rules []SecurityRule) {
	slices.SortStableFunc(rules, func(a, b SecurityRule) int {
		if c := cmp.Compare(a.Priority, b.Priority); c != 0 {
			return c
		}
		if a.Action != b.Action {
			if a.Action == Deny {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.ID, b.ID)
	})
}

// DefaultSecurityRules mirror a cloud default group: SSH, RDP and ping from anywhere.
func DefaultSecurityRules() []SecurityRuleInput {
	var rules []SecurityRuleInput
	for _, cidr := range []string{"0.0.0.0/0", "::/0"} {
		rules = append(rules,
			SecurityRuleInput{Direction: Ingress, Action: Allow, Priority: 100, Protocol: ProtocolTCP, PortFrom: 22, PortTo: 22, CIDR: cidr, Description: "SSH"},
			SecurityRuleInput{Direction: Ingress, Action: Allow, Priority: 100, Protocol: ProtocolTCP, PortFrom: 3389, PortTo: 3389, CIDR: cidr, Description: "远程桌面"},
			SecurityRuleInput{Direction: Ingress, Action: Allow, Priority: 100, Protocol: ProtocolICMP, CIDR: cidr, Description: "Ping"},
		)
	}
	return rules
}
