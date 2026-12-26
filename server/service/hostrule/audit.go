package hostrule

import (
	"sync"
	"time"

	hostruleRes "hostrules/server/model/hostrule/response"

	"hostrules/pkg/agentstream"
)

const (
	MaxAuditBatch   = 32
	retainedAudits  = 4096
	maxAuditPage    = 200
	maxAuditSummary = 240
)

type auditStore struct {
	mu      sync.RWMutex
	next    uint64
	records [retainedAudits]hostruleRes.AuditRecord
	seen    map[string]struct{}
}

var audits = &auditStore{seen: make(map[string]struct{})}

type AuditService struct{}

func (s *AuditService) AppendAudits(agentID string, records []*agentstream.AuditEvent) {
	audits.append(agentID, records)
}

func (s *AuditService) GetAuditEventList(agentID string, after uint64) hostruleRes.AuditPage {
	return audits.page(agentID, after)
}

func (s *auditStore) append(agentID string, records []*agentstream.AuditEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	for _, event := range records {
		record, valid := auditRecord(event, now)
		if !valid {
			continue
		}
		key := agentID + "\x00" + record.Time.Format(time.RFC3339Nano) + "\x00" + itoa(record.Serial)
		if _, exists := s.seen[key]; exists {
			continue
		}
		s.next++
		record.ID, record.AgentID = s.next, agentID
		if s.next > retainedAudits {
			old := s.records[(record.ID-1-retainedAudits)%retainedAudits]
			delete(s.seen, old.AgentID+"\x00"+old.Time.Format(time.RFC3339Nano)+"\x00"+itoa(old.Serial))
		}
		s.records[(record.ID-1)%retainedAudits] = record
		s.seen[key] = struct{}{}
	}
}

func (s *auditStore) page(agentID string, after uint64) hostruleRes.AuditPage {
	s.mu.RLock()
	defer s.mu.RUnlock()
	page := hostruleRes.AuditPage{Cursor: s.next, List: []hostruleRes.AuditRecord{}}
	oldest := uint64(1)
	if s.next > retainedAudits {
		oldest = s.next - retainedAudits + 1
	}
	if after > 0 && after < oldest-1 {
		page.Reset = true
		after = oldest - 1
	}
	if after > s.next {
		page.Reset = true
		after = 0
	}
	start := after + 1
	if start < oldest {
		start = oldest
	}
	for id := start; id <= s.next && len(page.List) < maxAuditPage; id++ {
		record := s.records[(id-1)%retainedAudits]
		if agentID != "" && record.AgentID != agentID {
			continue
		}
		page.List = append(page.List, record)
		page.Cursor = id
	}
	if len(page.List) == maxAuditPage {
		return page
	}
	page.Cursor = s.next
	return page
}

func auditRecord(event *agentstream.AuditEvent, now time.Time) (hostruleRes.AuditRecord, bool) {
	if event == nil || event.GetType() == "" || len(event.GetType()) > 64 || event.GetSerial() == 0 {
		return hostruleRes.AuditRecord{}, false
	}
	if len(event.GetResult()) > 16 || len(event.GetAccount()) > 120 || len(event.GetAddress()) > 120 ||
		len(event.GetExecutable()) > 120 || len(event.GetSummary()) > maxAuditSummary {
		return hostruleRes.AuditRecord{}, false
	}
	stamp := time.Unix(0, event.GetTimestampUnixNano()).UTC()
	if stamp.After(now.Add(5*time.Minute)) || stamp.Before(time.Unix(0, 0)) {
		return hostruleRes.AuditRecord{}, false
	}
	return hostruleRes.AuditRecord{
		Time: stamp, Serial: event.GetSerial(), Type: event.GetType(), Result: event.GetResult(),
		Account: event.GetAccount(), Address: event.GetAddress(), Executable: event.GetExecutable(), Summary: event.GetSummary(),
	}, true
}

func itoa(value uint64) string {
	if value == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[i:])
}
