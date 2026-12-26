package hostrule

import "github.com/gin-gonic/gin"

type FlowRouter struct{}

func (s *FlowRouter) InitFlowRouter(Router *gin.RouterGroup) {
	flowRouter := Router.Group("flow")
	{
		flowRouter.GET("getFlowList", flowApi.GetFlowList)
		flowRouter.GET("getTopology", flowApi.GetTopology)
	}
}
