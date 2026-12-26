package hostrule

import (
	"hostrules/server/global"

	"go.uber.org/zap"
	wire "hostrules/pkg/hostrule"
)

// AgentService serves the gRPC stream. The connection identity comes from the host certificate.
type AgentService struct{}

// Policy returns the host's current snapshot and a channel closed by the next policy change.
func (s *AgentService) Policy(agentID string) (wire.Policy, <-chan struct{}, bool) {
	changed := policyChanges()
	host, ok := lookupHost(agentID)
	if !ok {
		return wire.Policy{}, nil, false
	}
	policy, err := buildPolicy(global.GVA_DB, host)
	if err != nil {
		global.GVA_LOG.Error("生成主机策略失败", zap.String("agentId", agentID), zap.Error(err))
		return wire.Policy{}, nil, false
	}
	return policy, changed, true
}

func (s *AgentService) Report(agentID string, report wire.Report) error {
	host, ok := lookupHost(agentID)
	if !ok {
		return ErrHost
	}
	if host.Platform != report.Platform {
		return ErrPlatform
	}
	recordReport(agentID, report)
	return nil
}

// ProjectGroup returns the host's project group, used to tag its connection records.
func (s *AgentService) ProjectGroup(agentID string) (uint, bool) {
	host, ok := lookupHost(agentID)
	return host.ProjectGroupID, ok
}
