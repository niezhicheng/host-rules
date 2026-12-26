package system

import "github.com/gin-gonic/gin"

type DatabaseRouter struct{}

func (s *DatabaseRouter) InitDatabaseRouter(Router *gin.RouterGroup) {
	databaseRouter := Router.Group("system")
	{
		databaseRouter.GET("getDatabase", databaseApi.GetDatabase)
		databaseRouter.POST("testDatabase", databaseApi.TestDatabase)
		databaseRouter.POST("switchDatabase", databaseApi.SwitchDatabase)
	}
}
