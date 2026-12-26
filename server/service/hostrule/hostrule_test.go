package hostrule_test

import (
	"errors"
	"testing"
	"time"

	"hostrules/server/global"
	"hostrules/server/internal/testdb"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"
	"hostrules/server/service"
	hostruleService "hostrules/server/service/hostrule"

	"hostrules/pkg/agentstream"
	wire "hostrules/pkg/hostrule"
)

var services = service.ServiceGroupApp.HostruleServiceGroup

func revision(t *testing.T) uint64 {
	t.Helper()
	var row hostrule.PolicyRevision
	if err := global.GVA_DB.First(&row, 1).Error; err != nil {
		t.Fatal(err)
	}
	return row.Revision
}

func register(t *testing.T, agentID string) hostrule.Host {
	t.Helper()
	enrollment, err := services.RegisterHost(hostruleReq.RegisterHost{AgentID: agentID, Platform: "linux"})
	if err != nil {
		t.Fatal(err)
	}
	return enrollment.Host
}

func rule(groupID uint, direction string, priority uint8, action, cidr string) hostrule.SecurityRule {
	return hostrule.SecurityRule{SecurityGroupID: groupID, Direction: direction, Action: action, Priority: priority,
		Protocol: wire.ProtocolTCP, PortFrom: 443, PortTo: 443, CIDR: cidr}
}

func hostRule(hostID uint, direction string, priority uint8, action, cidr string) hostrule.HostRule {
	return hostrule.HostRule{HostID: hostID, Direction: direction, Action: action, Priority: priority,
		Protocol: wire.ProtocolTCP, PortFrom: 443, PortTo: 443, CIDR: cidr}
}

func TestRegisterHostStartsUnfiltered(t *testing.T) {
	testdb.Open(t)
	groups, total, err := services.GetSecurityGroupInfoList(hostruleReq.SecurityGroupSearch{})
	if err != nil || total != 1 || !groups[0].IsDefault || groups[0].IngressRules != 6 || groups[0].Description != "放行 SSH、远程桌面和 Ping，可按需加入主机" {
		t.Fatalf("default group: %+v %d %v", groups, total, err)
	}
	host := register(t, "lab-01")
	if host.ID == 0 || revision(t) != 0 {
		t.Fatalf("enrollment: %+v revision %d", host, revision(t))
	}
	found, err := services.FindHost(host.ID)
	if err != nil || len(found.SecurityGroupIDs) != 0 {
		t.Fatalf("registered host: %+v %v", found, err)
	}
	if policy, _, _ := services.Policy("lab-01"); policy.Filtering || len(policy.Rules) != 0 {
		t.Fatalf("new host filters traffic: %+v", policy)
	}
	if _, err := services.RegisterHost(hostruleReq.RegisterHost{AgentID: "lab-01", Platform: "linux"}); !errors.Is(err, hostruleService.ErrHostDuplicate) {
		t.Fatalf("duplicate host: %v", err)
	}
	if _, err := services.RegisterHost(hostruleReq.RegisterHost{AgentID: "bad id", Platform: "linux"}); !errors.Is(err, hostruleService.ErrHostID) {
		t.Fatalf("invalid host ID: %v", err)
	}
	if _, err := services.RegisterHost(hostruleReq.RegisterHost{AgentID: "lab-02", Platform: "linux", ProjectGroupID: 9}); !errors.Is(err, hostruleService.ErrProjectGroup) {
		t.Fatalf("unknown project group: %v", err)
	}
	if !services.Registered("lab-01") || services.Registered("missing") {
		t.Fatal("agent registration lookup")
	}
}

func TestDefaultGroupDescriptionRefresh(t *testing.T) {
	testdb.Open(t)
	if err := global.GVA_DB.Model(&hostrule.SecurityGroup{}).Where("id = ?", 1).
		Update("description", "新主机自动加入，放行 SSH、远程桌面和 Ping").Error; err != nil {
		t.Fatal(err)
	}
	if err := services.EnsureDefaultSecurityGroup(); err != nil {
		t.Fatal(err)
	}
	group, err := services.GetSecurityGroup(1)
	if err != nil || group.Description != "放行 SSH、远程桌面和 Ping，可按需加入主机" {
		t.Fatalf("legacy description: %+v %v", group, err)
	}
	group.Description = "机房默认放行"
	if err := services.UpdateSecurityGroup(group); err != nil {
		t.Fatal(err)
	}
	if err := services.EnsureDefaultSecurityGroup(); err != nil {
		t.Fatal(err)
	}
	group, err = services.GetSecurityGroup(1)
	if err != nil || group.Description != "机房默认放行" {
		t.Fatalf("custom description overwritten: %+v %v", group, err)
	}
}

func TestSecurityGroupLifecycle(t *testing.T) {
	testdb.Open(t)
	sg := hostrule.SecurityGroup{Name: " web ", Description: "前端"}
	if err := services.CreateSecurityGroup(&sg); err != nil || sg.ID == 0 || sg.Name != "web" {
		t.Fatalf("create: %+v %v", sg, err)
	}
	if err := services.CreateSecurityGroup(&hostrule.SecurityGroup{Name: "WEB"}); !errors.Is(err, hostruleService.ErrSecurityGroupDuplicate) {
		t.Fatalf("duplicate name: %v", err)
	}
	sg.Name = "web-servers"
	if err := services.UpdateSecurityGroup(sg); err != nil {
		t.Fatal(err)
	}
	if err := services.DeleteSecurityGroup(1); !errors.Is(err, hostruleService.ErrDefaultSecurityGroup) {
		t.Fatalf("deleted default group: %v", err)
	}
	r := rule(sg.ID, wire.Ingress, 1, wire.Allow, "10.0.0.0/8")
	if err := services.CreateSecurityRule(&r); err != nil {
		t.Fatal(err)
	}
	host := register(t, "lab-01")
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID, SecurityGroupIDs: []uint{sg.ID}}); err != nil {
		t.Fatal(err)
	}
	if err := services.DeleteSecurityGroup(sg.ID); !errors.Is(err, hostruleService.ErrSecurityGroupInUse) {
		t.Fatalf("deleted group in use: %v", err)
	}
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID}); err != nil {
		t.Fatal(err)
	}
	if err := services.DeleteSecurityGroup(sg.ID); err != nil {
		t.Fatal(err)
	}
	var rules int64
	global.GVA_DB.Model(&hostrule.SecurityRule{}).Where("security_group_id = ?", sg.ID).Count(&rules)
	if rules != 0 {
		t.Fatal("rules of a deleted group remain")
	}
	// The name of a deleted group can be reused.
	if err := services.CreateSecurityGroup(&hostrule.SecurityGroup{Name: "web-servers"}); err != nil {
		t.Fatal(err)
	}
}

func TestSecurityRulesAndEffectiveOrder(t *testing.T) {
	testdb.Open(t)
	sg := hostrule.SecurityGroup{Name: "web"}
	if err := services.CreateSecurityGroup(&sg); err != nil {
		t.Fatal(err)
	}
	host := register(t, "lab-01")
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID, SecurityGroupIDs: []uint{1, sg.ID}}); err != nil {
		t.Fatal(err)
	}
	before := revision(t)
	allow := rule(sg.ID, wire.Ingress, 5, wire.Allow, "192.168.1.7/24")
	deny := rule(sg.ID, wire.Ingress, 5, wire.Deny, "10.0.0.0/8")
	icmp := hostrule.SecurityRule{SecurityGroupID: sg.ID, Direction: wire.Egress, Action: wire.Deny, Priority: 1, Protocol: wire.ProtocolICMP, PortFrom: 7, PortTo: 9, CIDR: "::/0"}
	for _, r := range []*hostrule.SecurityRule{&allow, &deny, &icmp} {
		if err := services.CreateSecurityRule(r); err != nil {
			t.Fatal(err)
		}
	}
	if allow.CIDR != "192.168.1.0/24" || icmp.PortFrom != 0 || icmp.PortTo != 0 || revision(t) != before+3 {
		t.Fatalf("normalized rules: %+v %+v revision %d", allow, icmp, revision(t))
	}
	duplicate := rule(sg.ID, wire.Ingress, 5, wire.Allow, "192.168.1.0/24")
	duplicate.Description = "same match"
	if err := services.CreateSecurityRule(&duplicate); !errors.Is(err, hostruleService.ErrDuplicateRule) {
		t.Fatalf("duplicate rule: %v", err)
	}
	moved := allow
	moved.SecurityGroupID = 1
	if err := services.UpdateSecurityRule(moved); !errors.Is(err, hostruleService.ErrRuleGroupChange) {
		t.Fatalf("moved rule: %v", err)
	}
	if err := services.UpdateSecurityRule(allow); err != nil || revision(t) != before+3 {
		t.Fatalf("unchanged update bumped the revision: %v", err)
	}
	invalid := rule(sg.ID, wire.Ingress, 0, wire.Allow, "10.0.0.0/8")
	if err := services.CreateSecurityRule(&invalid); !errors.As(err, new(wire.ValidationError)) {
		t.Fatalf("invalid priority: %v", err)
	}

	list, total, err := services.GetSecurityRuleInfoList(hostruleReq.SecurityRuleSearch{SecurityGroupID: sg.ID})
	if err != nil || total != 3 || list[0].ID != icmp.ID || list[1].ID != deny.ID || list[2].ID != allow.ID {
		t.Fatalf("evaluation order: %+v %v", list, err)
	}
	effective, err := services.GetEffectiveRules(host.ID)
	if err != nil || !effective.Filtering || len(effective.Rules) != 9 || effective.Rules[0].ID != icmp.ID || effective.Rules[0].SecurityGroupName != "web" {
		t.Fatalf("effective rules: %+v %v", effective, err)
	}
	if err := services.DeleteSecurityRule(icmp.ID); err != nil || revision(t) != before+4 {
		t.Fatalf("delete: %v revision %d", err, revision(t))
	}
}

func TestHostRulesPrecedeSecurityGroups(t *testing.T) {
	testdb.Open(t)
	host := register(t, "lab-01")
	// Rules of the host alone turn filtering on.
	own := hostRule(host.ID, wire.Ingress, 100, wire.Deny, "10.1.2.3/8")
	if err := services.CreateHostRule(&own); err != nil || own.CIDR != "10.0.0.0/8" || revision(t) != 1 {
		t.Fatalf("create: %+v %v revision %d", own, err, revision(t))
	}
	policy, _, _ := services.Policy("lab-01")
	if !policy.Filtering || len(policy.Rules) != 1 || policy.Rules[0].ID != uint64(own.ID) {
		t.Fatalf("policy with host rules only: %+v", policy)
	}
	// Priority 100 on the host still precedes priority 1 in a group.
	sg := hostrule.SecurityGroup{Name: "web"}
	if err := services.CreateSecurityGroup(&sg); err != nil {
		t.Fatal(err)
	}
	groupRule := rule(sg.ID, wire.Ingress, 1, wire.Allow, "0.0.0.0/0")
	if err := services.CreateSecurityRule(&groupRule); err != nil {
		t.Fatal(err)
	}
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID, SecurityGroupIDs: []uint{sg.ID}}); err != nil {
		t.Fatal(err)
	}
	first := hostRule(host.ID, wire.Ingress, 5, wire.Allow, "10.9.0.0/16")
	if err := services.CreateHostRule(&first); err != nil {
		t.Fatal(err)
	}
	policy, _, _ = services.Policy("lab-01")
	if len(policy.Rules) != 3 || policy.Rules[0].ID != uint64(first.ID) || policy.Rules[1].ID != uint64(own.ID) || policy.Rules[2].ID != uint64(groupRule.ID) {
		t.Fatalf("merged order: %+v", policy.Rules)
	}
	effective, err := services.GetEffectiveRules(host.ID)
	if err != nil || len(effective.Rules) != 3 || effective.Rules[0].Source != "host" || effective.Rules[0].SecurityGroupName != "" ||
		effective.Rules[2].Source != "securityGroup" || effective.Rules[2].SecurityGroupName != "web" {
		t.Fatalf("effective rules: %+v %v", effective, err)
	}

	duplicate := hostRule(host.ID, wire.Ingress, 100, wire.Deny, "10.0.0.0/8")
	if err := services.CreateHostRule(&duplicate); !errors.Is(err, hostruleService.ErrDuplicateHostRule) {
		t.Fatalf("duplicate: %v", err)
	}
	other := register(t, "lab-02")
	moved := own
	moved.HostID = other.ID
	if err := services.UpdateHostRule(moved); !errors.Is(err, hostruleService.ErrRuleHostChange) {
		t.Fatalf("moved rule: %v", err)
	}
	before := revision(t)
	if err := services.UpdateHostRule(own); err != nil || revision(t) != before {
		t.Fatalf("unchanged update bumped the revision: %v", err)
	}
	own.Action = wire.Allow
	if err := services.UpdateHostRule(own); err != nil || revision(t) != before+1 {
		t.Fatalf("update: %v", err)
	}
	list, total, err := services.GetHostRuleInfoList(hostruleReq.HostRuleSearch{HostID: host.ID})
	if err != nil || total != 2 || list[0].ID != first.ID || list[1].Action != wire.Allow {
		t.Fatalf("list: %+v %v", list, err)
	}
	if _, _, err := services.GetHostRuleInfoList(hostruleReq.HostRuleSearch{HostID: 999}); !errors.Is(err, hostruleService.ErrHost) {
		t.Fatalf("list of unknown host: %v", err)
	}
	if err := services.CreateHostRule(&hostrule.HostRule{HostID: 999, Direction: wire.Ingress, Action: wire.Allow, Priority: 1, Protocol: wire.ProtocolAll, CIDR: "::/0"}); !errors.Is(err, hostruleService.ErrHost) {
		t.Fatalf("rule for unknown host: %v", err)
	}

	for _, id := range []uint{first.ID, own.ID} {
		if err := services.DeleteHostRule(id); err != nil {
			t.Fatal(err)
		}
	}
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID}); err != nil {
		t.Fatal(err)
	}
	if policy, _, _ = services.Policy("lab-01"); policy.Filtering {
		t.Fatalf("host without rules or groups still filters: %+v", policy)
	}

	for i := range 200 {
		r := hostRule(host.ID, wire.Egress, 50, wire.Allow, "10."+itoa(i)+".0.0/16")
		if err := services.CreateHostRule(&r); err != nil {
			t.Fatal(err)
		}
	}
	extra := hostRule(host.ID, wire.Ingress, 1, wire.Allow, "192.0.2.0/24")
	if err := services.CreateHostRule(&extra); !errors.Is(err, hostruleService.ErrHostOwnRuleLimit) {
		t.Fatalf("host rule limit: %v", err)
	}
}

func TestHostLimits(t *testing.T) {
	testdb.Open(t)
	host := register(t, "lab-01")
	var ids []uint
	for _, name := range []string{"a", "b", "c", "d", "e", "f"} {
		sg := hostrule.SecurityGroup{Name: name}
		if err := services.CreateSecurityGroup(&sg); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sg.ID)
	}
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID, SecurityGroupIDs: ids}); !errors.Is(err, hostruleService.ErrHostGroupLimit) {
		t.Fatalf("six groups: %v", err)
	}
	fill := func(groupID uint, count int, base byte) {
		for i := range count {
			r := rule(groupID, wire.Ingress, 50, wire.Allow, "10."+string('0'+base)+"."+itoa(i)+".0/24")
			if err := services.CreateSecurityRule(&r); err != nil {
				t.Fatal(err)
			}
		}
	}
	fill(ids[0], 200, 1)
	fill(ids[1], 57, 2)
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID, SecurityGroupIDs: ids[:2]}); !errors.Is(err, hostruleService.ErrHostRuleLimit) {
		t.Fatalf("merged rule limit on join: %v", err)
	}
	if found, _ := services.FindHost(host.ID); len(found.SecurityGroupIDs) != 0 {
		t.Fatalf("failed join changed the host's groups: %v", found.SecurityGroupIDs)
	}
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID, SecurityGroupIDs: []uint{ids[0]}}); err != nil {
		t.Fatal(err)
	}
	// The host's own rules count toward the merged limit of 256 per direction.
	for i := range 56 {
		r := hostRule(host.ID, wire.Ingress, 50, wire.Allow, "172.16."+itoa(i)+".0/24")
		if err := services.CreateHostRule(&r); err != nil {
			t.Fatal(err)
		}
	}
	over := hostRule(host.ID, wire.Ingress, 50, wire.Allow, "172.17.0.0/24")
	if err := services.CreateHostRule(&over); !errors.Is(err, hostruleService.ErrHostRuleLimit) {
		t.Fatalf("merged limit with host rules: %v", err)
	}
	outbound := hostRule(host.ID, wire.Egress, 50, wire.Allow, "172.17.0.0/24")
	if err := services.CreateHostRule(&outbound); err != nil {
		t.Fatalf("the egress direction has its own limit: %v", err)
	}
	before := revision(t)
	extra := hostrule.SecurityGroup{Name: "g"}
	if err := services.CreateSecurityGroup(&extra); err != nil {
		t.Fatal(err)
	}
	r := rule(ids[0], wire.Ingress, 1, wire.Allow, "192.0.2.0/24")
	if err := services.CreateSecurityRule(&r); !errors.Is(err, hostruleService.ErrGroupRuleLimit) {
		t.Fatalf("group rule limit: %v", err)
	}
	if revision(t) != before {
		t.Fatal("rejected rule changed the revision")
	}
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return itoa(i/10) + string(rune('0'+i%10))
}

func TestAgentPolicyReportAndChanges(t *testing.T) {
	testdb.Open(t)
	host := register(t, "agent-a")
	_, changed, ok := services.Policy("agent-a")
	if !ok {
		t.Fatal("rejected the registered agent")
	}
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID, SecurityGroupIDs: []uint{1}}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(time.Second):
		t.Fatal("joining a group was not signalled")
	}
	policy, changed, _ := services.Policy("agent-a")
	if !policy.Filtering || len(policy.Rules) != 6 || policy.Revision != 1 {
		t.Fatalf("policy in the default group: %+v", policy)
	}
	if _, _, ok := services.Policy("missing"); ok {
		t.Fatal("accepted an unknown agent")
	}
	if err := services.Report("agent-a", wire.Report{Platform: "windows"}); !errors.Is(err, hostruleService.ErrPlatform) {
		t.Fatalf("platform mismatch: %v", err)
	}
	applied := uint64(1)
	if err := services.Report("agent-a", wire.Report{Platform: "linux", Hostname: "alpha", Mode: "enforce", AppliedRevision: &applied}); err != nil {
		t.Fatal(err)
	}
	list, total, err := services.GetHostInfoList(hostruleReq.HostSearch{})
	if err != nil || total != 1 || list[0].Hostname != "alpha" || list[0].LastSeen == nil || list[0].Platform != "linux" {
		t.Fatalf("host list: %+v %v", list, err)
	}
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changed:
	case <-time.After(time.Second):
		t.Fatal("policy change was not signalled")
	}
	policy, _, _ = services.Policy("agent-a")
	if policy.Filtering || len(policy.Rules) != 0 || policy.Revision != 2 {
		t.Fatalf("policy after leaving every group: %+v", policy)
	}
}

func TestProtection(t *testing.T) {
	testdb.Open(t)
	host := register(t, "xdp-host")
	settings, err := services.FindProtection(host.ID)
	if err != nil || settings.Config != wire.DefaultProtection() {
		t.Fatalf("default protection: %+v %v", settings, err)
	}
	config := wire.DefaultProtection()
	config.Enabled = true
	revision, err := services.SaveProtection(hostruleReq.SaveProtection{HostID: host.ID, Protection: config})
	if err != nil || revision != 1 {
		t.Fatalf("save: %d %v", revision, err)
	}
	if again, _ := services.SaveProtection(hostruleReq.SaveProtection{HostID: host.ID, Protection: config}); again != 1 {
		t.Fatal("unchanged settings bumped the revision")
	}
	policy, _, _ := services.Policy("xdp-host")
	if !policy.Protection.Enabled || policy.Protection.SYNSource != config.SYNSource {
		t.Fatalf("policy protection: %+v", policy.Protection)
	}
	config.SYNSource = 2_000_000
	if _, err := services.SaveProtection(hostruleReq.SaveProtection{HostID: host.ID, Protection: config}); err == nil {
		t.Fatal("accepted an invalid rate")
	}
}

func TestDiscardEnrollment(t *testing.T) {
	testdb.Open(t)
	host := register(t, "never-connected")
	if err := services.SetHostSecurityGroups(hostruleReq.SetHostSecurityGroups{ID: host.ID, SecurityGroupIDs: []uint{1}}); err != nil {
		t.Fatal(err)
	}
	own := hostRule(host.ID, wire.Ingress, 1, wire.Allow, "10.0.0.0/8")
	if err := services.CreateHostRule(&own); err != nil {
		t.Fatal(err)
	}
	if err := services.DiscardEnrollment("never-connected"); err != nil {
		t.Fatal(err)
	}
	if _, err := services.GetHost(host.ID); !errors.Is(err, hostruleService.ErrHost) {
		t.Fatalf("discarded host remains: %v", err)
	}
	var bindings int64
	global.GVA_DB.Model(&hostrule.HostSecurityGroup{}).Where("host_id = ?", host.ID).Count(&bindings)
	if bindings != 0 {
		t.Fatal("discarded host still belongs to a security group")
	}
	var ownRules int64
	global.GVA_DB.Unscoped().Model(&hostrule.HostRule{}).Where("host_id = ?", host.ID).Count(&ownRules)
	if ownRules != 0 {
		t.Fatal("rules of a discarded host remain")
	}
	// The agent ID can be registered again after it was discarded.
	register(t, "never-connected")

	register(t, "seen-host")
	if err := services.Report("seen-host", wire.Report{Platform: "linux"}); err != nil {
		t.Fatal(err)
	}
	if err := services.DiscardEnrollment("seen-host"); err != nil {
		t.Fatal(err)
	}
	if services.HostPlatform("seen-host") != "linux" {
		t.Fatal("discarded a host whose agent already connected")
	}
}

func TestProjectGroups(t *testing.T) {
	testdb.Open(t)
	group := hostrule.ProjectGroup{Name: "office"}
	if err := services.CreateProjectGroup(&group); err != nil {
		t.Fatal(err)
	}
	if err := services.CreateProjectGroup(&hostrule.ProjectGroup{Name: "Office"}); !errors.Is(err, hostruleService.ErrProjectGroupDuplicate) {
		t.Fatalf("duplicate project group: %v", err)
	}
	if err := services.CreateProjectGroup(&hostrule.ProjectGroup{Name: "默认分组"}); !errors.Is(err, hostruleService.ErrProjectGroupReserved) {
		t.Fatalf("reserved project group: %v", err)
	}
	host := register(t, "lab-01")
	if err := services.MoveHost(hostruleReq.MoveHost{ID: host.ID, ProjectGroupID: group.ID}); err != nil {
		t.Fatal(err)
	}
	if err := services.DeleteProjectGroup(group.ID); !errors.Is(err, hostruleService.ErrProjectGroupInUse) {
		t.Fatalf("deleted group in use: %v", err)
	}
	inGroup := group.ID
	list, total, err := services.GetHostInfoList(hostruleReq.HostSearch{ProjectGroupID: &inGroup})
	if err != nil || total != 1 || list[0].ProjectGroupID != group.ID {
		t.Fatalf("filter by project group: %+v %v", list, err)
	}
	if err := services.MoveHost(hostruleReq.MoveHost{ID: host.ID}); err != nil {
		t.Fatal(err)
	}
	if err := services.DeleteProjectGroup(group.ID); err != nil {
		t.Fatal(err)
	}
}

func TestTopologyDirectionsAndOverlappingGroupAddresses(t *testing.T) {
	testdb.Open(t)
	for _, name := range []string{"office-a", "office-b"} {
		if err := services.CreateProjectGroup(&hostrule.ProjectGroup{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	for _, h := range []struct {
		id    string
		group uint
	}{{"topo-alpha", 1}, {"topo-beta", 1}, {"topo-other", 2}} {
		if _, err := services.RegisterHost(hostruleReq.RegisterHost{AgentID: h.id, ProjectGroupID: h.group, Platform: "linux"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := services.Report("topo-alpha", wire.Report{Platform: "linux"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	record := func(local, remote string, direction agentstream.Direction) []*agentstream.Flow {
		return []*agentstream.Flow{{LocalAddress: local, RemoteAddress: remote, Protocol: 6,
			Direction: direction, Outcome: agentstream.Outcome_ESTABLISHED, TimestampUnixNano: now.UnixNano()}}
	}
	services.AppendFlows("topo-alpha", 1, record("10.0.0.1", "10.0.0.2", agentstream.Direction_OUTBOUND))
	services.AppendFlows("topo-beta", 1, record("10.0.0.2", "10.0.0.1", agentstream.Direction_INBOUND))
	services.AppendFlows("topo-other", 2, record("10.0.0.2", "10.0.0.1", agentstream.Direction_OUTBOUND))

	group := uint(1)
	topology, err := services.GetTopology(hostruleReq.TopologySearch{Minutes: 5, FlowFilter: hostruleReq.FlowFilter{ProjectGroupID: &group}})
	if err != nil || topology.Summary.Hosts != 2 || topology.Summary.Online != 1 || topology.Summary.Inbound != 1 ||
		topology.Summary.Outbound != 1 || len(topology.Nodes) != 2 || len(topology.Links) != 1 {
		t.Fatalf("unexpected topology: %#v %v", topology, err)
	}
	if link := topology.Links[0]; link.Source != "host/topo-alpha" || link.Target != "host/topo-beta" || link.Records != 2 {
		t.Fatalf("direction of reported connections: %#v", link)
	}
	other, _ := services.GetTopology(hostruleReq.TopologySearch{FlowFilter: hostruleReq.FlowFilter{AgentID: "topo-other"}})
	if len(other.Links) != 1 || other.Links[0].Target != "peer/2/10.0.0.1" {
		t.Fatalf("matched a different office with the same addresses: %#v", other)
	}
}
