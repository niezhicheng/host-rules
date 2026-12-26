package telemetry

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"hostrules/pkg/agentstream"
)

var (
	errInactive    = errors.New("no connection capture scope configured")
	errUnsupported = errors.New("unsupported: 当前系统不支持连接采集")
)

type Queue struct {
	records chan *agentstream.Flow
	dropped atomic.Uint64
	status  atomic.Pointer[string]
}

func NewQueue() *Queue {
	q := &Queue{records: make(chan *agentstream.Flow, 256)}
	q.SetStatus("initializing")
	return q
}

func (q *Queue) SetStatus(status string) {
	q.status.Store(&status)
}

func (q *Queue) Status() (string, uint64) {
	return *q.status.Load(), q.dropped.Load()
}

func (q *Queue) Drop(count int) {
	q.dropped.Add(uint64(count))
}

func (q *Queue) push(record *agentstream.Flow) {
	select {
	case q.records <- record:
	default:
		q.Drop(1)
	}
}

func (q *Queue) Batch(maximum int) []*agentstream.Flow {
	if len(q.records) == 0 {
		return nil
	}
	batch := make([]*agentstream.Flow, 0, maximum)
	for len(batch) < maximum {
		select {
		case record := <-q.records:
			batch = append(batch, record)
		default:
			return batch
		}
	}
	return batch
}

func (q *Queue) Collect(ctx context.Context, cgroup string) {
	for ctx.Err() == nil {
		err := capture(ctx, cgroup, q.push, q.SetStatus)
		if err == nil || ctx.Err() != nil {
			return
		}
		message := []rune(err.Error())
		q.SetStatus(string(message[:min(len(message), 256)]))
		if errors.Is(err, errInactive) || errors.Is(err, errUnsupported) {
			return
		}
		timer := time.NewTimer(30 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
