package xdp

import "hostrules/pkg/hostrule"

type Guard interface {
	Replace(hostrule.Protection) error
	Stats() (hostrule.ProtectionReport, error)
	Close() error
}
