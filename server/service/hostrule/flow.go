package hostrule

import (
	"context"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"time"

	hostruleReq "hostrules/server/model/hostrule/request"
	hostruleRes "hostrules/server/model/hostrule/response"

	"hostrules/pkg/agentstream"
)

const (
	MaxFlowBatch  = 64
	retainedFlows = 8192
	maxFlowPage   = 200
)

// flowStore keeps the most recent connection records in a ring buffer in memory.
type flowStore struct {
	mu      sync.RWMutex
	next    uint64
	records [retainedFlows]hostruleRes.FlowRecord
	changed chan struct{}
}

var flows = &flowStore{changed: make(chan struct{})}

type FlowService struct{}

func (s *FlowService) AppendFlows(agentID string, projectGroupID uint, records []*agentstream.Flow) {
	flows.append(agentID, projectGroupID, records)
}

// GetFlowList returns records after the cursor. With wait set it blocks until new records arrive or ctx ends.
func (s *FlowService) GetFlowList(ctx context.Context, info hostruleReq.FlowSearch) hostruleRes.FlowPage {
	cursor := info.After
	for {
		page, changed := flows.page(cursor, info.FlowFilter)
		if !info.Wait || page.Reset || len(page.List) > 0 || ctx.Err() != nil {
			return page
		}
		cursor = page.Cursor
		select {
		case <-ctx.Done():
			return page
		case <-changed:
		}
	}
}

func (f *flowStore) append(agentID string, projectGroupID uint, records []*agentstream.Flow) {
	f.mu.Lock()
	defer f.mu.Unlock()
	before := f.next
	now := time.Now().UTC()
	for _, flow := range records {
		record, valid := flowRecord(flow, now)
		if !valid {
			continue
		}
		f.next++
		record.ID, record.AgentID, record.ProjectGroupID = f.next, agentID, projectGroupID
		f.records[(record.ID-1)%retainedFlows] = record
	}
	if f.next != before {
		close(f.changed)
		f.changed = make(chan struct{})
	}
}

func flowRecord(flow *agentstream.Flow, now time.Time) (hostruleRes.FlowRecord, bool) {
	local, localErr := netip.ParseAddr(flow.GetLocalAddress())
	remote, remoteErr := netip.ParseAddr(flow.GetRemoteAddress())
	if localErr != nil || remoteErr != nil || flow.GetLocalPort() > 65535 || flow.GetRemotePort() > 65535 ||
		flow.GetProtocol() == 0 || flow.GetProtocol() > 255 {
		return hostruleRes.FlowRecord{}, false
	}
	record := hostruleRes.FlowRecord{
		LocalAddress: local.Unmap().String(), LocalPort: flow.GetLocalPort(),
		RemoteAddress: remote.Unmap().String(), RemotePort: flow.GetRemotePort(),
		Time: now, Application: flow.GetApplication(),
	}
	if runes := []rune(record.Application); len(runes) > 320 {
		record.Application = string(runes[:320])
	}
	if captured := time.Unix(0, flow.GetTimestampUnixNano()).UTC(); !captured.Before(now.Add(-24*time.Hour)) && !captured.After(now.Add(time.Minute)) {
		record.Time = captured
	}
	switch flow.GetDirection() {
	case agentstream.Direction_INBOUND:
		record.Direction = "inbound"
	case agentstream.Direction_OUTBOUND:
		record.Direction = "outbound"
	default:
		return hostruleRes.FlowRecord{}, false
	}
	switch flow.GetOutcome() {
	case agentstream.Outcome_ESTABLISHED:
		record.Outcome = "established"
	case agentstream.Outcome_ALLOWED:
		record.Outcome = "allowed"
	case agentstream.Outcome_BLOCKED:
		record.Outcome = "blocked"
	default:
		return hostruleRes.FlowRecord{}, false
	}
	switch flow.GetProtocol() {
	case 6:
		record.Protocol = "TCP"
	case 17:
		record.Protocol = "UDP"
	case 1, 58:
		record.Protocol = "ICMP"
	default:
		record.Protocol = strconv.FormatUint(uint64(flow.GetProtocol()), 10)
	}
	return record, true
}

func matchFlow(filter hostruleReq.FlowFilter, record hostruleRes.FlowRecord) bool {
	return (filter.AgentID == "" || filter.AgentID == record.AgentID) &&
		(filter.Direction == "" || filter.Direction == record.Direction) &&
		(filter.ProjectGroupID == nil || *filter.ProjectGroupID == record.ProjectGroupID)
}

func (f *flowStore) page(cursor uint64, filter hostruleReq.FlowFilter) (hostruleRes.FlowPage, <-chan struct{}) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	oldest := f.next - min(f.next, retainedFlows)
	reset := cursor > f.next || (cursor != 0 && cursor < oldest)
	if reset {
		cursor = oldest
	}
	page := hostruleRes.FlowPage{Cursor: f.next, List: make([]hostruleRes.FlowRecord, 0), Reset: reset}
	for id := f.next; id > max(cursor, oldest) && len(page.List) < maxFlowPage; id-- {
		if record := f.records[(id-1)%retainedFlows]; matchFlow(filter, record) {
			page.List = append(page.List, record)
		}
	}
	slices.Reverse(page.List)
	return page, f.changed
}

func (f *flowStore) recent(since time.Time) []hostruleRes.FlowRecord {
	f.mu.RLock()
	defer f.mu.RUnlock()
	oldest := f.next - min(f.next, retainedFlows)
	recent := make([]hostruleRes.FlowRecord, 0, f.next-oldest)
	for id := f.next; id > oldest; id-- {
		record := f.records[(id-1)%retainedFlows]
		if !record.Time.Before(since) {
			recent = append(recent, record)
		}
	}
	return recent
}
