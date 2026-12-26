package hostrule

import "github.com/gin-gonic/gin"

type HostRuleRouter struct{}

func (s *HostRuleRouter) InitHostRuleRouter(Router *gin.RouterGroup) {
	hostRuleRouter := Router.Group("hostRule")
	{
		hostRuleRouter.POST("createHostRule", hostRuleApi.CreateHostRule)
		hostRuleRouter.DELETE("deleteHostRule", hostRuleApi.DeleteHostRule)
		hostRuleRouter.PUT("updateHostRule", hostRuleApi.UpdateHostRule)
		hostRuleRouter.GET("findHostRule", hostRuleApi.FindHostRule)
		hostRuleRouter.GET("getHostRuleList", hostRuleApi.GetHostRuleList)
	}
}
