//go:build !linux

package telemetry

import "context"

func (a *AuditLog) Collect(ctx context.Context) {
	<-ctx.Done()
}
