//go:build !linux && !windows

package telemetry

import (
	"context"

	"hostrules/pkg/agentstream"
)

func capture(_ context.Context, _ string, _ func(*agentstream.Flow), _ func(string)) error {
	return errInactive
}
