package system

import "hostrules/server/service"

type ApiGroup struct {
	BaseApi
	UserApi
	DatabaseApi
}

var userService = service.ServiceGroupApp.SystemServiceGroup.UserService
