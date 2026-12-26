package system

import v1 "hostrules/server/api/v1"

type RouterGroup struct {
	BaseRouter
	UserRouter
	DatabaseRouter
}

var (
	baseApi     = v1.ApiGroupApp.SystemApiGroup.BaseApi
	userApi     = v1.ApiGroupApp.SystemApiGroup.UserApi
	databaseApi = v1.ApiGroupApp.SystemApiGroup.DatabaseApi
)
