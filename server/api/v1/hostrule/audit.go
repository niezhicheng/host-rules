package hostrule

import (
	"hostrules/server/model/common/response"

	"github.com/gin-gonic/gin"
)

type AuditApi struct{}

// GetAuditEventList 获取主机最近上报的安全审计事件
// @Tags      Audit
// @Security  ApiKeyAuth
// @Param     agentId  query     string  false  "主机标识"
// @Param     after    query     int     false  "上一页返回的游标"
// @Success   200      {object}  response.Response{data=hostruleRes.AuditPage,msg=string}  "获取成功"
// @Router    /audit/getAuditEventList [get]
func (a *AuditApi) GetAuditEventList(c *gin.Context) {
	var req struct {
		AgentID string `form:"agentId" binding:"omitempty,max=64"`
		After   uint64 `form:"after"`
	}
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OkWithData(auditService.GetAuditEventList(req.AgentID, req.After), c)
}
