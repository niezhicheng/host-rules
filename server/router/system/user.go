package system

import "github.com/gin-gonic/gin"

type UserRouter struct{}

func (s *UserRouter) InitUserRouter(Router *gin.RouterGroup) {
	userRouter := Router.Group("user")
	{
		userRouter.GET("getUserInfo", userApi.GetUserInfo)
		userRouter.POST("logout", userApi.Logout)
	}
}
