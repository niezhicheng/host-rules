package initialize_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"hostrules/server/initialize"
	"hostrules/server/internal/testdb"

	"github.com/gin-gonic/gin"
)

type apiClient struct {
	t      *testing.T
	router http.Handler
	token  string
}

type reply struct {
	Code int             `json:"code"`
	Msg  string          `json:"msg"`
	Data json.RawMessage `json:"data"`
}

func (a *apiClient) call(method, path string, body any) (int, reply) {
	a.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	var r reply
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		a.t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
	}
	return rec.Code, r
}

// ok calls the API, requires code 0 and decodes data into out.
func (a *apiClient) ok(method, path string, body, out any) {
	a.t.Helper()
	status, r := a.call(method, path, body)
	if status != http.StatusOK || r.Code != 0 {
		a.t.Fatalf("%s %s: %d %+v", method, path, status, r)
	}
	if out != nil {
		if err := json.Unmarshal(r.Data, out); err != nil {
			a.t.Fatal(err)
		}
	}
}

func (a *apiClient) fail(method, path string, body any) string {
	a.t.Helper()
	status, r := a.call(method, path, body)
	if status != http.StatusOK || r.Code != 7 {
		a.t.Fatalf("%s %s should fail with code 7: %d %+v", method, path, status, r)
	}
	return r.Msg
}

type page[T any] struct {
	List     []T   `json:"list"`
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"pageSize"`
}

func TestRouterGinVueAdminConventions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testdb.Open(t)
	api := &apiClient{t: t, router: initialize.Routers()}

	api.ok(http.MethodGet, "/api/health", nil, nil)
	if status, r := api.call(http.MethodGet, "/api/host/getHostList", nil); status != http.StatusUnauthorized || r.Code != 7 {
		t.Fatalf("anonymous request: %d %+v", status, r)
	}
	api.fail(http.MethodPost, "/api/base/login", map[string]string{"username": "admin", "password": "wrong"})
	var login struct {
		Token string `json:"token"`
		User  struct {
			UserName string `json:"userName"`
		} `json:"user"`
	}
	api.ok(http.MethodPost, "/api/base/login", map[string]string{"username": "admin", "password": testdb.AdminPassword}, &login)
	if len(login.Token) != 64 || login.User.UserName != "admin" {
		t.Fatalf("login: %+v", login)
	}
	api.token = login.Token
	api.ok(http.MethodGet, "/api/user/getUserInfo", nil, nil)

	var group struct {
		ID   uint   `json:"ID"`
		Name string `json:"name"`
	}
	api.ok(http.MethodPost, "/api/projectGroup/createProjectGroup", map[string]string{"name": "office"}, &group)
	api.ok(http.MethodPut, "/api/projectGroup/updateProjectGroup", map[string]any{"ID": group.ID, "name": "head-office"}, nil)
	api.ok(http.MethodGet, "/api/projectGroup/findProjectGroup?ID="+strconv.Itoa(int(group.ID)), nil, &group)
	if group.Name != "head-office" {
		t.Fatalf("updated project group: %+v", group)
	}

	var sg struct {
		ID        uint `json:"ID"`
		IsDefault bool `json:"isDefault"`
	}
	api.ok(http.MethodPost, "/api/securityGroup/createSecurityGroup", map[string]string{"name": "web", "description": "前端"}, &sg)
	if msg := api.fail(http.MethodPost, "/api/securityGroup/createSecurityGroup", map[string]string{"name": "web"}); msg != "创建失败:安全组名称已存在" {
		t.Fatalf("duplicate message: %q", msg)
	}
	var groups page[struct {
		ID           uint   `json:"ID"`
		Description  string `json:"description"`
		IngressRules int64  `json:"ingressRules"`
	}]
	api.ok(http.MethodGet, "/api/securityGroup/getSecurityGroupList?page=1&pageSize=1", nil, &groups)
	if groups.Total != 2 || len(groups.List) != 1 || groups.Page != 1 || groups.PageSize != 1 || groups.List[0].IngressRules != 6 {
		t.Fatalf("paged security groups: %+v", groups)
	}
	var defaults page[struct {
		Description string `json:"description"`
	}]
	api.ok(http.MethodGet, "/api/securityGroup/getSecurityGroupList", nil, &defaults)
	if defaults.Page != 1 || defaults.PageSize != 10 || defaults.List[0].Description != "放行 SSH、远程桌面和 Ping，可按需加入主机" {
		t.Fatalf("default paging: %+v", defaults)
	}

	api.ok(http.MethodPost, "/api/securityRule/createSecurityRule", map[string]any{
		"securityGroupId": sg.ID, "direction": "ingress", "action": "allow", "priority": 1,
		"protocol": "tcp", "portFrom": 443, "portTo": 443, "cidr": "0.0.0.0/0",
	}, nil)
	var rules page[struct {
		ID   uint   `json:"ID"`
		CIDR string `json:"cidr"`
	}]
	api.ok(http.MethodGet, "/api/securityRule/getSecurityRuleList?securityGroupId="+strconv.Itoa(int(sg.ID))+"&pageSize=200", nil, &rules)
	if rules.Total != 1 {
		t.Fatalf("rules: %+v", rules)
	}
	api.fail(http.MethodGet, "/api/securityRule/getSecurityRuleList", nil)

	var enrollment struct {
		ID      uint   `json:"ID"`
		AgentID string `json:"agentId"`
	}
	api.ok(http.MethodPost, "/api/host/registerHost", map[string]any{"agentId": "lab-01", "projectGroupId": group.ID, "platform": "linux"}, &enrollment)
	if enrollment.ID == 0 || enrollment.AgentID != "lab-01" {
		t.Fatalf("enrollment: %+v", enrollment)
	}
	api.ok(http.MethodPut, "/api/host/setHostSecurityGroups", map[string]any{"ID": enrollment.ID, "securityGroupIds": []uint{1, sg.ID}}, nil)
	var host struct {
		ID               uint   `json:"ID"`
		AgentID          string `json:"agentId"`
		Platform         string `json:"platform"`
		SecurityGroupIDs []uint `json:"securityGroupIds"`
		TokenDigest      string `json:"tokenDigest"`
	}
	api.ok(http.MethodGet, "/api/host/findHost?ID="+strconv.Itoa(int(enrollment.ID)), nil, &host)
	if host.AgentID != "lab-01" || host.Platform != "linux" || len(host.SecurityGroupIDs) != 2 || host.TokenDigest != "" {
		t.Fatalf("host: %+v", host)
	}
	var hosts page[struct {
		AgentID string `json:"agentId"`
	}]
	api.ok(http.MethodGet, "/api/host/getHostList?projectGroupId="+strconv.Itoa(int(group.ID))+"&securityGroupId="+strconv.Itoa(int(sg.ID)), nil, &hosts)
	if hosts.Total != 1 || hosts.Page != 1 || hosts.PageSize != 10 || hosts.List[0].AgentID != "lab-01" {
		t.Fatalf("host filters: %+v", hosts)
	}
	var effective struct {
		Filtering bool `json:"filtering"`
		Rules     []struct {
			SecurityGroupName string `json:"securityGroupName"`
		} `json:"rules"`
	}
	api.ok(http.MethodGet, "/api/securityRule/getEffectiveRules?hostId="+strconv.Itoa(int(enrollment.ID)), nil, &effective)
	if !effective.Filtering || len(effective.Rules) != 7 || effective.Rules[0].SecurityGroupName != "web" {
		t.Fatalf("effective rules: %+v", effective)
	}

	hostID := strconv.Itoa(int(enrollment.ID))
	var own struct {
		ID     uint   `json:"ID"`
		HostID uint   `json:"hostId"`
		CIDR   string `json:"cidr"`
	}
	api.ok(http.MethodPost, "/api/hostRule/createHostRule", map[string]any{
		"hostId": enrollment.ID, "direction": "ingress", "action": "deny", "priority": 100,
		"protocol": "tcp", "portFrom": 8080, "portTo": 8090, "cidr": "203.0.113.9/24",
	}, &own)
	if own.ID == 0 || own.HostID != enrollment.ID || own.CIDR != "203.0.113.0/24" {
		t.Fatalf("host rule: %+v", own)
	}
	api.ok(http.MethodPut, "/api/hostRule/updateHostRule", map[string]any{
		"ID": own.ID, "hostId": enrollment.ID, "direction": "ingress", "action": "allow", "priority": 100,
		"protocol": "tcp", "portFrom": 8080, "portTo": 8090, "cidr": "203.0.113.0/24", "description": "内部服务",
	}, nil)
	var ownRules page[struct {
		Action string `json:"action"`
	}]
	api.ok(http.MethodGet, "/api/hostRule/getHostRuleList?hostId="+hostID, nil, &ownRules)
	if ownRules.Total != 1 || ownRules.Page != 1 || ownRules.PageSize != 10 || ownRules.List[0].Action != "allow" {
		t.Fatalf("host rules: %+v", ownRules)
	}
	api.fail(http.MethodGet, "/api/hostRule/getHostRuleList", nil)
	var merged struct {
		Rules []struct {
			ID     uint   `json:"ID"`
			Source string `json:"source"`
		} `json:"rules"`
	}
	api.ok(http.MethodGet, "/api/securityRule/getEffectiveRules?hostId="+hostID, nil, &merged)
	if len(merged.Rules) != 8 || merged.Rules[0].ID != own.ID || merged.Rules[0].Source != "host" || merged.Rules[1].Source != "securityGroup" {
		t.Fatalf("host rules come first: %+v", merged)
	}
	api.ok(http.MethodDelete, "/api/hostRule/deleteHostRule", map[string]uint{"ID": own.ID}, nil)
	api.fail(http.MethodGet, "/api/hostRule/findHostRule?ID="+strconv.Itoa(int(own.ID)), nil)

	var protection struct {
		Config struct {
			Enabled   bool   `json:"enabled"`
			SYNSource uint32 `json:"synSource"`
		} `json:"config"`
	}
	api.ok(http.MethodGet, "/api/protection/findProtection?hostId="+strconv.Itoa(int(enrollment.ID)), nil, &protection)
	if protection.Config.SYNSource != 200 {
		t.Fatalf("default protection: %+v", protection)
	}
	api.ok(http.MethodPut, "/api/protection/saveProtection", map[string]any{"hostId": enrollment.ID, "enabled": true, "synSource": 100}, nil)

	api.fail(http.MethodDelete, "/api/securityGroup/deleteSecurityGroup", map[string]uint{"ID": sg.ID})
	api.ok(http.MethodPut, "/api/host/setHostSecurityGroups", map[string]any{"ID": enrollment.ID, "securityGroupIds": []uint{}}, nil)
	api.ok(http.MethodDelete, "/api/securityGroup/deleteSecurityGroup", map[string]uint{"ID": sg.ID}, nil)

	var flows struct {
		List []any `json:"list"`
	}
	api.ok(http.MethodGet, "/api/flow/getFlowList?direction=inbound", nil, &flows)
	api.fail(http.MethodGet, "/api/flow/getFlowList?direction=sideways", nil)
	api.ok(http.MethodGet, "/api/flow/getTopology?minutes=15", nil, nil)
	api.fail(http.MethodGet, "/api/flow/getTopology?minutes=7", nil)

	if status, _ := api.call(http.MethodGet, "/api/agent/downloadWindows", nil); status != http.StatusUnauthorized {
		t.Fatalf("agent download without agent credentials: %d", status)
	}
	api.ok(http.MethodPost, "/api/user/logout", nil, nil)
	if status, _ := api.call(http.MethodGet, "/api/user/getUserInfo", nil); status != http.StatusUnauthorized {
		t.Fatal("session still valid after logout")
	}
}
