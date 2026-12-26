package hostrule

import (
	"hostrules/server/global"
	"hostrules/server/model/common/response"
	hostruleReq "hostrules/server/model/hostrule/request"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type ProtectionApi struct{}

// FindProtection 获取主机的抗攻击配置，未保存过时返回默认值
// @Tags      Protection
// @Security  ApiKeyAuth
// @Param     data  query     hostruleReq.ProtectionSearch  true  "主机ID"
// @Success   200   {object}  response.Response{data=hostruleRes.ProtectionResponse,msg=string}  "查询成功"
// @Router    /protection/findProtection [get]
func (a *ProtectionApi) FindProtection(c *gin.Context) {
	var req hostruleReq.ProtectionSearch
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	res, err := protectionService.FindProtection(req.HostID)
	if err != nil {
		global.GVA_LOG.Error("查询失败!", zap.Error(err))
		response.FailWithMessage("查询失败:"+err.Error(), c)
		return
	}
	response.OkWithData(res, c)
}

// SaveProtection 保存主机的抗攻击配置并立即下发
// @Tags      Protection
// @Security  ApiKeyAuth
// @Param     data  body      hostruleReq.SaveProtection  true  "主机ID及限速配置"
// @Success   200   {object}  response.Response{data=hostruleRes.ProtectionResponse,msg=string}  "保存成功"
// @Router    /protection/saveProtection [put]
func (a *ProtectionApi) SaveProtection(c *gin.Context) {
	var req hostruleReq.SaveProtection
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	revision, err := protectionService.SaveProtection(req)
	if err != nil {
		global.GVA_LOG.Error("保存失败!", zap.Error(err))
		response.FailWithMessage("保存失败:"+err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"revision": revision}, "保存成功", c)
}
