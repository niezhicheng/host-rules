package v1

import (
	"hostrules/server/api/v1/hostrule"
	"hostrules/server/api/v1/system"
)

type ApiGroup struct {
	SystemApiGroup   system.ApiGroup
	HostruleApiGroup hostrule.ApiGroup
}

var ApiGroupApp = new(ApiGroup)
