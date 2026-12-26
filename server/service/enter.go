package service

import (
	"hostrules/server/service/hostrule"
	"hostrules/server/service/system"
)

type ServiceGroup struct {
	SystemServiceGroup   system.ServiceGroup
	HostruleServiceGroup hostrule.ServiceGroup
}

var ServiceGroupApp = new(ServiceGroup)
