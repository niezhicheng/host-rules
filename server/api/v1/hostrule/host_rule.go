package hostrule

import (
	"hostrules/server/global"
	"hostrules/server/model/common/request"
	"hostrules/server/model/common/response"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type HostRuleApi struct{}

// CreateHostRule 创建主机自定义规则，保存后立即下发
// @Tags      HostRule
// @Security  ApiKeyAuth
// @Param     data  body      hostrule.HostRule  true  "主机ID, 方向, 授权策略, 优先级, 协议, 端口, 授权对象, 描述"
// @Success   200   {object}  response.Response{data=hostrule.HostRule,msg=string}  "创建成功"
// @Router    /hostRule/createHostRule [post]
func (a *HostRuleApi) CreateHostRule(c *gin.Context) {
	var rule hostrule.HostRule
	if err := c.ShouldBindJSON(&rule); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := hostRuleService.CreateHostRule(&rule); err != nil {
		global.GVA_LOG.Error("创建失败!", zap.Error(err))
		response.FailWithMessage("创建失败:"+err.Error(), c)
		return
	}
	response.OkWithDetailed(rule, "创建成功", c)
}

// DeleteHostRule 删除主机自定义规则
// @Tags      HostRule
// @Security  ApiKeyAuth
// @Param     data  body      request.GetById  true  "规则ID"
// @Success   200   {object}  response.Response{msg=string}  "删除成功"
// @Router    /hostRule/deleteHostRule [delete]
func (a *HostRuleApi) DeleteHostRule(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := hostRuleService.DeleteHostRule(req.Uint()); err != nil {
		global.GVA_LOG.Error("删除失败!", zap.Error(err))
		response.FailWithMessage("删除失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// UpdateHostRule 更新主机自定义规则，规则不能移动到其他主机
// @Tags      HostRule
// @Security  ApiKeyAuth
// @Param     data  body      hostrule.HostRule  true  "规则ID及全部字段"
// @Success   200   {object}  response.Response{msg=string}  "更新成功"
// @Router    /hostRule/updateHostRule [put]
func (a *HostRuleApi) UpdateHostRule(c *gin.Context) {
	var rule hostrule.HostRule
	if err := c.ShouldBindJSON(&rule); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := hostRuleService.UpdateHostRule(rule); err != nil {
		global.GVA_LOG.Error("更新失败!", zap.Error(err))
		response.FailWithMessage("更新失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("更新成功", c)
}

// FindHostRule 用id查询主机自定义规则
// @Tags      HostRule
// @Security  ApiKeyAuth
// @Param     data  query     request.GetById  true  "规则ID"
// @Success   200   {object}  response.Response{data=hostrule.HostRule,msg=string}  "查询成功"
// @Router    /hostRule/findHostRule [get]
func (a *HostRuleApi) FindHostRule(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	rule, err := hostRuleService.GetHostRule(req.Uint())
	if err != nil {
		global.GVA_LOG.Error("查询失败!", zap.Error(err))
		response.FailWithMessage("查询失败:"+err.Error(), c)
		return
	}
	response.OkWithData(rule, c)
}

// GetHostRuleList 分页获取主机自定义规则，按匹配顺序排列
// @Tags      HostRule
// @Security  ApiKeyAuth
// @Param     data  query     hostruleReq.HostRuleSearch  true  "主机ID, 页码, 每页大小"
// @Success   200   {object}  response.Response{data=response.PageResult,msg=string}  "获取成功"
// @Router    /hostRule/getHostRuleList [get]
func (a *HostRuleApi) GetHostRuleList(c *gin.Context) {
	var pageInfo hostruleReq.HostRuleSearch
	if err := c.ShouldBindQuery(&pageInfo); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	pageInfo.Normalize()
	list, total, err := hostRuleService.GetHostRuleInfoList(pageInfo)
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage("获取失败:"+err.Error(), c)
		return
	}
	response.OkWithDetailed(response.PageResult{
		List:     list,
		Total:    total,
		Page:     pageInfo.Page,
		PageSize: pageInfo.PageSize,
	}, "获取成功", c)
}
