package hostrule

import (
	"sync"
	"time"

	"hostrules/server/model/hostrule"
	hostruleRes "hostrules/server/model/hostrule/response"

	wire "hostrules/pkg/hostrule"
)

type hostReport struct {
	wire.Report
	LastSeen time.Time
}

// Heartbeats are kept in memory only; after a restart hosts show as offline until they report again.
var reports = struct {
	sync.RWMutex
	byAgent map[string]hostReport
}{byAgent: make(map[string]hostReport)}

func recordReport(agentID string, report wire.Report) {
	reports.Lock()
	reports.byAgent[agentID] = hostReport{Report: report, LastSeen: time.Now().UTC()}
	reports.Unlock()
}

func forgetReport(agentID string) {
	reports.Lock()
	delete(reports.byAgent, agentID)
	reports.Unlock()
}

func reportFor(agentID string) (hostReport, bool) {
	reports.RLock()
	defer reports.RUnlock()
	report, ok := reports.byAgent[agentID]
	return report, ok
}

func hostResponse(host hostrule.Host) hostruleRes.HostResponse {
	res := hostruleRes.HostResponse{Host: host, SecurityGroupIDs: []uint{}, Audit: wire.AuditPolicy{Rules: []string{}}}
	for _, group := range host.SecurityGroups {
		res.SecurityGroupIDs = append(res.SecurityGroupIDs, group.ID)
	}
	if report, ok := reportFor(host.AgentID); ok {
		r := report.Report
		res.Hostname, res.Protection = r.Hostname, r.Protection
		res.TelemetryStatus, res.TelemetryDropped = r.TelemetryStatus, r.TelemetryDropped
		res.AuditStatus = r.AuditStatus
		res.Audit = r.Audit
		if res.Audit.Rules == nil {
			res.Audit.Rules = []string{}
		}
		lastSeen := report.LastSeen
		res.LastSeen = &lastSeen
		res.Transport = "grpc"
	}
	return res
}
