package hostrule

import "github.com/gin-gonic/gin"

type SecurityRuleRouter struct{}

func (s *SecurityRuleRouter) InitSecurityRuleRouter(Router *gin.RouterGroup) {
	securityRuleRouter := Router.Group("securityRule")
	{
		securityRuleRouter.POST("createSecurityRule", securityRuleApi.CreateSecurityRule)
		securityRuleRouter.DELETE("deleteSecurityRule", securityRuleApi.DeleteSecurityRule)
		securityRuleRouter.PUT("updateSecurityRule", securityRuleApi.UpdateSecurityRule)
		securityRuleRouter.GET("findSecurityRule", securityRuleApi.FindSecurityRule)
		securityRuleRouter.GET("getSecurityRuleList", securityRuleApi.GetSecurityRuleList)
		securityRuleRouter.GET("getEffectiveRules", securityRuleApi.GetEffectiveRules)
	}
}
