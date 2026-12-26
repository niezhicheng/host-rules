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

type SecurityRuleApi struct{}

// CreateSecurityRule 创建安全组规则，保存后立即下发
// @Tags      SecurityRule
// @Security  ApiKeyAuth
// @Param     data  body      hostrule.SecurityRule  true  "安全组ID, 方向, 授权策略, 优先级, 协议, 端口, 授权对象, 描述"
// @Success   200   {object}  response.Response{data=hostrule.SecurityRule,msg=string}  "创建成功"
// @Router    /securityRule/createSecurityRule [post]
func (a *SecurityRuleApi) CreateSecurityRule(c *gin.Context) {
	var rule hostrule.SecurityRule
	if err := c.ShouldBindJSON(&rule); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := securityRuleService.CreateSecurityRule(&rule); err != nil {
		global.GVA_LOG.Error("创建失败!", zap.Error(err))
		response.FailWithMessage("创建失败:"+err.Error(), c)
		return
	}
	response.OkWithDetailed(rule, "创建成功", c)
}

// DeleteSecurityRule 删除安全组规则
// @Tags      SecurityRule
// @Security  ApiKeyAuth
// @Param     data  body      request.GetById  true  "规则ID"
// @Success   200   {object}  response.Response{msg=string}  "删除成功"
// @Router    /securityRule/deleteSecurityRule [delete]
func (a *SecurityRuleApi) DeleteSecurityRule(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := securityRuleService.DeleteSecurityRule(req.Uint()); err != nil {
		global.GVA_LOG.Error("删除失败!", zap.Error(err))
		response.FailWithMessage("删除失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// UpdateSecurityRule 更新安全组规则，规则不能移动到其他安全组
// @Tags      SecurityRule
// @Security  ApiKeyAuth
// @Param     data  body      hostrule.SecurityRule  true  "规则ID及全部字段"
// @Success   200   {object}  response.Response{msg=string}  "更新成功"
// @Router    /securityRule/updateSecurityRule [put]
func (a *SecurityRuleApi) UpdateSecurityRule(c *gin.Context) {
	var rule hostrule.SecurityRule
	if err := c.ShouldBindJSON(&rule); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := securityRuleService.UpdateSecurityRule(rule); err != nil {
		global.GVA_LOG.Error("更新失败!", zap.Error(err))
		response.FailWithMessage("更新失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("更新成功", c)
}

// FindSecurityRule 用id查询安全组规则
// @Tags      SecurityRule
// @Security  ApiKeyAuth
// @Param     data  query     request.GetById  true  "规则ID"
// @Success   200   {object}  response.Response{data=hostrule.SecurityRule,msg=string}  "查询成功"
// @Router    /securityRule/findSecurityRule [get]
func (a *SecurityRuleApi) FindSecurityRule(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	rule, err := securityRuleService.GetSecurityRule(req.Uint())
	if err != nil {
		global.GVA_LOG.Error("查询失败!", zap.Error(err))
		response.FailWithMessage("查询失败:"+err.Error(), c)
		return
	}
	response.OkWithData(rule, c)
}

// GetSecurityRuleList 分页获取安全组的规则，按匹配顺序排列
// @Tags      SecurityRule
// @Security  ApiKeyAuth
// @Param     data  query     hostruleReq.SecurityRuleSearch  true  "安全组ID, 页码, 每页大小"
// @Success   200   {object}  response.Response{data=response.PageResult,msg=string}  "获取成功"
// @Router    /securityRule/getSecurityRuleList [get]
func (a *SecurityRuleApi) GetSecurityRuleList(c *gin.Context) {
	var pageInfo hostruleReq.SecurityRuleSearch
	if err := c.ShouldBindQuery(&pageInfo); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	pageInfo.Normalize()
	list, total, err := securityRuleService.GetSecurityRuleInfoList(pageInfo)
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

// GetEffectiveRules 获取主机合并后实际执行的规则
// @Tags      SecurityRule
// @Security  ApiKeyAuth
// @Param     data  query     hostruleReq.EffectiveRuleSearch  true  "主机ID"
// @Success   200   {object}  response.Response{data=hostruleRes.EffectiveRules,msg=string}  "获取成功"
// @Router    /securityRule/getEffectiveRules [get]
func (a *SecurityRuleApi) GetEffectiveRules(c *gin.Context) {
	var req hostruleReq.EffectiveRuleSearch
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	rules, err := securityRuleService.GetEffectiveRules(req.HostID)
	if err != nil {
		global.GVA_LOG.Error("获取失败!", zap.Error(err))
		response.FailWithMessage("获取失败:"+err.Error(), c)
		return
	}
	response.OkWithData(rules, c)
}
