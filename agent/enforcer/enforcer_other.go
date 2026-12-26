//go:build !linux

package enforcer

import "hostrules/pkg/hostrule"

func Open() (Backend, error) {
	return pending{}, nil
}

type pending struct{}

func (pending) Replace(policy hostrule.Policy) error {
	if policy.Filtering {
		return ErrNotImplemented
	}
	return nil
}

func (pending) Close() error { return nil }
