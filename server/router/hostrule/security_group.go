package hostrule

import "github.com/gin-gonic/gin"

type SecurityGroupRouter struct{}

func (s *SecurityGroupRouter) InitSecurityGroupRouter(Router *gin.RouterGroup) {
	securityGroupRouter := Router.Group("securityGroup")
	{
		securityGroupRouter.POST("createSecurityGroup", securityGroupApi.CreateSecurityGroup)
		securityGroupRouter.DELETE("deleteSecurityGroup", securityGroupApi.DeleteSecurityGroup)
		securityGroupRouter.PUT("updateSecurityGroup", securityGroupApi.UpdateSecurityGroup)
		securityGroupRouter.GET("findSecurityGroup", securityGroupApi.FindSecurityGroup)
		securityGroupRouter.GET("getSecurityGroupList", securityGroupApi.GetSecurityGroupList)
	}
}
