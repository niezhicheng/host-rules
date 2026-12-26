package router

import (
	"hostrules/server/router/hostrule"
	"hostrules/server/router/system"
)

type RouterGroup struct {
	System   system.RouterGroup
	Hostrule hostrule.RouterGroup
}

var RouterGroupApp = new(RouterGroup)
