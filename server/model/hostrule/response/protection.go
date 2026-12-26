package response

import wire "hostrules/pkg/hostrule"

type ProtectionResponse struct {
	Config   wire.Protection `json:"config"`
	Revision uint64          `json:"revision"`
}
