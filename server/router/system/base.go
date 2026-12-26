package system

import "github.com/gin-gonic/gin"

type BaseRouter struct{}

func (s *BaseRouter) InitBaseRouter(Router *gin.RouterGroup) {
	baseRouter := Router.Group("base")
	{
		baseRouter.POST("login", baseApi.Login)
	}
	Router.GET("health", baseApi.Health)
}
