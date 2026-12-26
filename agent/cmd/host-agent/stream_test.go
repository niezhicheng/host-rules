package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hostrules/pkg/hostrule"
)

type recordingBackend struct {
	mu      sync.Mutex
	applied []hostrule.Policy
}

func (b *recordingBackend) Replace(policy hostrule.Policy) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.applied = append(b.applied, policy)
	return nil
}

func (b *recordingBackend) Close() error { return nil }

func (b *recordingBackend) last() (hostrule.Policy, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.applied[len(b.applied)-1], len(b.applied)
}

func TestRollbackWhenControlPlaneUnreachable(t *testing.T) {
	rollbackAfter, probeEvery = 30*time.Millisecond, 5*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var reachable atomic.Bool
	backend := &recordingBackend{}
	a := &agentSync{
		life:    ctx,
		backend: backend,
		report:  hostrule.Report{Mode: "enforce"},
		probe: func(context.Context) error {
			if reachable.Load() {
				return nil
			}
			return errors.New("connection timed out")
		},
	}
	policy := func(revision uint64, port uint16) hostrule.Policy {
		return hostrule.Policy{Revision: revision, Filtering: true, Rules: []hostrule.SecurityRule{{ID: 1,
			SecurityRuleInput: hostrule.SecurityRuleInput{Direction: hostrule.Ingress, Action: hostrule.Allow, Priority: 1,
				Protocol: hostrule.ProtocolTCP, PortFrom: port, PortTo: port, CIDR: "0.0.0.0/0"}}}}
	}
	waitFor := func(check func() bool) {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
			a.mu.Lock()
			done := check()
			a.mu.Unlock()
			if done {
				return
			}
		}
		t.Fatal("timed out")
	}

	if !a.apply(policy(2, 22)) {
		t.Fatal("apply failed")
	}
	waitFor(func() bool { return a.rejected == 2 })
	if got, _ := backend.last(); got.Filtering {
		t.Fatalf("first policy should roll back to no filtering: %#v", got)
	}
	if a.report.AppliedRevision != nil || !strings.Contains(a.report.Error, "版本 2") || !strings.Contains(a.report.Error, "已停止过滤") {
		t.Fatalf("rollback should be reported: %#v", a.report)
	}
	_, calls := backend.last()
	if !a.apply(policy(2, 22)) {
		t.Fatal("a rejected revision should not be retried")
	}
	if _, again := backend.last(); again != calls {
		t.Fatal("a rejected revision must not be reapplied")
	}

	reachable.Store(true)
	a.apply(policy(3, 22))
	waitFor(func() bool { return a.confirmed != nil && a.confirmed.Revision == 3 })
	if a.report.Error != "" || *a.report.AppliedRevision != 3 {
		t.Fatalf("confirmed policy: %#v", a.report)
	}

	reachable.Store(false)
	a.apply(policy(4, 2222))
	waitFor(func() bool { return a.rejected == 4 })
	if got, _ := backend.last(); got.Revision != 3 || *a.report.AppliedRevision != 3 || !strings.Contains(a.report.Error, "恢复版本 3") {
		t.Fatalf("should restore the confirmed policy: %#v %#v", got, a.report)
	}

	a.apply(policy(5, 2222))
	a.apply(policy(6, 22))
	if a.confirmed.Revision != 6 {
		t.Fatalf("reverting to the confirmed rules needs no probe: %#v", a.confirmed)
	}
	time.Sleep(3 * rollbackAfter)
	if got, _ := backend.last(); got.Revision != 6 {
		t.Fatalf("a superseded check must not roll back newer rules: %#v", got)
	}
}
