package request

import wire "hostrules/pkg/hostrule"

type ProtectionSearch struct {
	HostID uint `json:"hostId" form:"hostId" binding:"required"`
}

type SaveProtection struct {
	HostID uint `json:"hostId" binding:"required"`
	wire.Protection
}
