package hostrule

import (
	"context"
	"time"

	"hostrules/server/global"
	"hostrules/server/model/common/response"
	hostruleReq "hostrules/server/model/hostrule/request"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type FlowApi struct{}

// GetFlowList 获取连接记录增量，wait=true 时没有新记录最多等待 20 秒
// @Tags      Flow
// @Security  ApiKeyAuth
// @Param     data  query     hostruleReq.FlowSearch  true  "游标, 是否等待, 过滤条件"
// @Success   200   {object}  response.Response{data=hostruleRes.FlowPage,msg=string}  "获取成功"
// @Router    /flow/getFlowList [get]
func (a *FlowApi) GetFlowList(c *gin.Context) {
	var req hostruleReq.FlowSearch
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	c.Header("Cache-Control", "no-store")
	response.OkWithData(flowService.GetFlowList(ctx, req), c)
}

// GetTopology 获取最近 5、15 或 60 分钟的连接拓扑
// @Tags      Flow
// @Security  ApiKeyAuth
// @Param     data  query     hostruleReq.TopologySearch  true  "时间范围(分钟), 过滤条件"
// @Success   200   {object}  response.Response{data=hostruleRes.Topology,msg=string}  "获取成功"
// @Router    /flow/getTopology [get]
func (a *FlowApi) GetTopology(c *gin.Context) {
	var req hostruleReq.TopologySearch
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	topology, err := flowService.GetTopology(req)
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage("获取失败:"+err.Error(), c)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OkWithData(topology, c)
}
