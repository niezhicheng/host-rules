package agentstream

import "hostrules/pkg/hostrule"

var (
	directions = map[string]RuleDirection{hostrule.Ingress: RuleDirection_INGRESS, hostrule.Egress: RuleDirection_EGRESS}
	actions    = map[string]RuleAction{hostrule.Allow: RuleAction_ALLOW, hostrule.Deny: RuleAction_DENY}
	protocols  = map[string]RuleProtocol{
		hostrule.ProtocolAll: RuleProtocol_ALL, hostrule.ProtocolTCP: RuleProtocol_TCP,
		hostrule.ProtocolUDP: RuleProtocol_UDP, hostrule.ProtocolICMP: RuleProtocol_ICMP,
	}
)

func reverse[K comparable, V comparable](m map[K]V) map[V]K {
	out := make(map[V]K, len(m))
	for k, v := range m {
		out[v] = k
	}
	return out
}

var (
	directionNames = reverse(directions)
	actionNames    = reverse(actions)
	protocolNames  = reverse(protocols)
)

func FromPolicy(policy hostrule.Policy) *PolicySnapshot {
	rules := make([]*SecurityRule, 0, len(policy.Rules))
	for _, rule := range policy.Rules {
		rules = append(rules, &SecurityRule{
			Id: rule.ID, SecurityGroupId: rule.SecurityGroupID, Direction: directions[rule.Direction],
			Action: actions[rule.Action], Priority: uint32(rule.Priority), Protocol: protocols[rule.Protocol],
			PortFrom: uint32(rule.PortFrom), PortTo: uint32(rule.PortTo), Cidr: rule.CIDR,
		})
	}
	ingress := policy.Protection
	return &PolicySnapshot{Revision: policy.Revision, Filtering: policy.Filtering, SecurityRules: rules, Ingress: &IngressProtection{
		Enabled: ingress.Enabled, SynSource: ingress.SYNSource, SynTotal: ingress.SYNTotal,
		UdpSource: ingress.UDPSource, UdpTotal: ingress.UDPTotal, IcmpSource: ingress.ICMPSource, IcmpTotal: ingress.ICMPTotal,
		ScanTargets: ingress.ScanTargets,
	}}
}

// ToPolicy validates every rule so the agent never installs a partially understood snapshot.
func ToPolicy(snapshot *PolicySnapshot) (hostrule.Policy, bool) {
	if snapshot == nil || len(snapshot.GetSecurityRules()) > 2*hostrule.MaxRulesPerDirection {
		return hostrule.Policy{}, false
	}
	policy := hostrule.Policy{
		Revision: snapshot.GetRevision(), Filtering: snapshot.GetFiltering(),
		Rules: make([]hostrule.SecurityRule, 0, len(snapshot.GetSecurityRules())),
	}
	counts := map[string]int{}
	for _, rule := range snapshot.GetSecurityRules() {
		if rule == nil || rule.GetPriority() > 100 || rule.GetPortFrom() > 65535 || rule.GetPortTo() > 65535 {
			return hostrule.Policy{}, false
		}
		input := hostrule.SecurityRuleInput{
			SecurityGroupID: rule.GetSecurityGroupId(), Direction: directionNames[rule.GetDirection()],
			Action: actionNames[rule.GetAction()], Priority: uint8(rule.GetPriority()), Protocol: protocolNames[rule.GetProtocol()],
			PortFrom: uint16(rule.GetPortFrom()), PortTo: uint16(rule.GetPortTo()), CIDR: rule.GetCidr(),
		}
		normalized, err := input.Normalize()
		if err != nil || normalized != input {
			return hostrule.Policy{}, false
		}
		if counts[input.Direction]++; counts[input.Direction] > hostrule.MaxRulesPerDirection {
			return hostrule.Policy{}, false
		}
		policy.Rules = append(policy.Rules, hostrule.SecurityRule{ID: rule.GetId(), SecurityRuleInput: input})
	}
	ingress := snapshot.GetIngress()
	policy.Protection = hostrule.Protection{
		Enabled: ingress.GetEnabled(), SYNSource: ingress.GetSynSource(), SYNTotal: ingress.GetSynTotal(),
		UDPSource: ingress.GetUdpSource(), UDPTotal: ingress.GetUdpTotal(), ICMPSource: ingress.GetIcmpSource(), ICMPTotal: ingress.GetIcmpTotal(),
		ScanTargets: ingress.GetScanTargets(),
	}
	return policy, policy.Protection.Validate() == nil
}

func FromReport(report hostrule.Report) *AgentMessage {
	ingress := report.Protection
	return &AgentMessage{Payload: &AgentMessage_Heartbeat{Heartbeat: &Heartbeat{
		Hostname: report.Hostname, Platform: report.Platform, Mode: report.Mode,
		ObservedRevision: report.ObservedRevision, AppliedRevision: report.AppliedRevision,
		Error: report.Error, TelemetryStatus: report.TelemetryStatus, TelemetryDropped: report.TelemetryDropped,
		AuditStatus: report.AuditStatus,
		Audit:       auditPolicy(report.Audit),
		Ingress: &ProtectionStatus{Status: ingress.Status, Interface: ingress.Interface, Syn: ingress.SYN,
			Udp: ingress.UDP, Icmp: ingress.ICMP, Scan: ingress.Scan, Connection: ingress.Connection},
	}}}
}

func ToReport(heartbeat *Heartbeat) (hostrule.Report, bool) {
	report := hostrule.Report{
		Hostname: heartbeat.GetHostname(), Platform: heartbeat.GetPlatform(), Mode: heartbeat.GetMode(),
		ObservedRevision: heartbeat.ObservedRevision, AppliedRevision: heartbeat.AppliedRevision,
		Error: heartbeat.GetError(), TelemetryStatus: heartbeat.GetTelemetryStatus(), TelemetryDropped: heartbeat.GetTelemetryDropped(),
		AuditStatus: heartbeat.GetAuditStatus(),
		Audit:       fromAuditPolicy(heartbeat.GetAudit()),
	}
	ingress := heartbeat.GetIngress()
	report.Protection = hostrule.ProtectionReport{
		Status: ingress.GetStatus(), Interface: ingress.GetInterface(), SYN: ingress.GetSyn(), UDP: ingress.GetUdp(),
		ICMP: ingress.GetIcmp(), Scan: ingress.GetScan(), Connection: ingress.GetConnection(),
	}
	valid := len(report.Protection.Status) <= 1024 && len(report.Protection.Interface) <= 64 && report.Hostname != "" && len(report.Hostname) <= 255 &&
		report.Platform != "" && len(report.Platform) <= 32 &&
		(report.Mode == "preview" || report.Mode == "enforce") &&
		len(report.Error) <= 2048 && len(report.TelemetryStatus) <= 1024 && len(report.AuditStatus) <= 64 &&
		validAudit(report.Audit)
	return report, valid
}

func auditPolicy(policy hostrule.AuditPolicy) *AuditPolicy {
	if policy.Enabled == "" && policy.Failure == "" && policy.BacklogLimit == "" && policy.Lost == "" && len(policy.Rules) == 0 && !policy.Truncated {
		return nil
	}
	return &AuditPolicy{
		Enabled: policy.Enabled, Failure: policy.Failure, BacklogLimit: policy.BacklogLimit,
		Lost: policy.Lost, Rules: policy.Rules, Truncated: policy.Truncated,
	}
}

func fromAuditPolicy(policy *AuditPolicy) hostrule.AuditPolicy {
	if policy == nil {
		return hostrule.AuditPolicy{}
	}
	return hostrule.AuditPolicy{
		Enabled: policy.GetEnabled(), Failure: policy.GetFailure(), BacklogLimit: policy.GetBacklogLimit(),
		Lost: policy.GetLost(), Rules: policy.GetRules(), Truncated: policy.GetTruncated(),
	}
}

func validAudit(policy hostrule.AuditPolicy) bool {
	if len(policy.Enabled) > 16 || len(policy.Failure) > 16 || len(policy.BacklogLimit) > 16 || len(policy.Lost) > 32 || len(policy.Rules) > 64 {
		return false
	}
	total := 0
	for _, rule := range policy.Rules {
		if rule == "" || len(rule) > 400 {
			return false
		}
		total += len(rule)
	}
	return total <= 24<<10
}
