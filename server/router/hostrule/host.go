package hostrule

import (
	"hostrules/server/middleware"

	"github.com/gin-gonic/gin"
)

type HostRouter struct{}

func (s *HostRouter) InitHostRouter(Router *gin.RouterGroup, PublicRouter *gin.RouterGroup) {
	hostRouter := Router.Group("host")
	{
		hostRouter.POST("registerHost", hostApi.RegisterHost)
		hostRouter.PUT("moveHost", hostApi.MoveHost)
		hostRouter.PUT("setHostSecurityGroups", hostApi.SetHostSecurityGroups)
		hostRouter.POST("installLinux", hostApi.InstallLinux)
		hostRouter.POST("issueHostIdentity", hostApi.IssueHostIdentity)
		hostRouter.GET("findHost", hostApi.FindHost)
		hostRouter.GET("getHostList", hostApi.GetHostList)
		hostRouter.GET("getAgentCertificate", hostApi.GetAgentCertificate)
	}
	agentRouter := PublicRouter.Group("agent").Use(middleware.AgentAuth())
	{
		agentRouter.GET("downloadWindows", hostApi.DownloadWindows)
	}
}
