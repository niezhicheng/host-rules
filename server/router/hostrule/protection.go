package hostrule

import "github.com/gin-gonic/gin"

type ProtectionRouter struct{}

func (s *ProtectionRouter) InitProtectionRouter(Router *gin.RouterGroup) {
	protectionRouter := Router.Group("protection")
	{
		protectionRouter.GET("findProtection", protectionApi.FindProtection)
		protectionRouter.PUT("saveProtection", protectionApi.SaveProtection)
	}
}
