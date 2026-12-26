package telemetry

import (
	"sync"

	"hostrules/pkg/agentstream"
)

const (
	auditBackfill   = 80
	auditQueueLimit = 256
	MaxAuditBatch   = 32
)

// AuditLog keeps recent host audit events until the control stream sends them.
type AuditLog struct {
	mu      sync.Mutex
	recent  []*agentstream.AuditEvent
	pending []*agentstream.AuditEvent
	dropped uint64
}

func NewAuditLog() *AuditLog {
	return &AuditLog{}
}

func (a *AuditLog) Batch(limit int) []*agentstream.AuditEvent {
	a.mu.Lock()
	defer a.mu.Unlock()
	if limit <= 0 || len(a.pending) == 0 {
		return nil
	}
	if limit > len(a.pending) {
		limit = len(a.pending)
	}
	batch := append([]*agentstream.AuditEvent(nil), a.pending[:limit]...)
	a.pending = a.pending[limit:]
	return batch
}

// Replay queues the recent events again after the control stream reconnects.
func (a *AuditLog) Replay() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pending = append([]*agentstream.AuditEvent(nil), a.recent...)
}

func (a *AuditLog) remember(event *agentstream.AuditEvent) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.recent = append(a.recent, event)
	if len(a.recent) > auditBackfill {
		a.recent = a.recent[len(a.recent)-auditBackfill:]
	}
	if len(a.pending) == auditQueueLimit {
		a.pending = a.pending[1:]
		a.dropped++
	}
	a.pending = append(a.pending, event)
}
