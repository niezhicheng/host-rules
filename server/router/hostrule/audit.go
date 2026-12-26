package hostrule

import "github.com/gin-gonic/gin"

type AuditRouter struct{}

func (s *AuditRouter) InitAuditRouter(Router *gin.RouterGroup) {
	auditRouter := Router.Group("audit")
	{
		auditRouter.GET("getAuditEventList", auditApi.GetAuditEventList)
	}
}
