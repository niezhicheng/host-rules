//go:build !linux

package xdp

import "errors"

func Open(_ string) (Guard, error) {
	return nil, errors.New("XDP is available on Linux only")
}
