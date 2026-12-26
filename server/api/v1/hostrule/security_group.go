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

type SecurityGroupApi struct{}

// CreateSecurityGroup 创建安全组
// @Tags      SecurityGroup
// @Security  ApiKeyAuth
// @Param     data  body      hostrule.SecurityGroup  true  "名称, 描述"
// @Success   200   {object}  response.Response{data=hostrule.SecurityGroup,msg=string}  "创建成功"
// @Router    /securityGroup/createSecurityGroup [post]
func (a *SecurityGroupApi) CreateSecurityGroup(c *gin.Context) {
	var sg hostrule.SecurityGroup
	if err := c.ShouldBindJSON(&sg); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := securityGroupService.CreateSecurityGroup(&sg); err != nil {
		global.GVA_LOG.Error("创建失败!", zap.Error(err))
		response.FailWithMessage("创建失败:"+err.Error(), c)
		return
	}
	response.OkWithDetailed(sg, "创建成功", c)
}

// DeleteSecurityGroup 删除安全组
// @Tags      SecurityGroup
// @Security  ApiKeyAuth
// @Param     data  body      request.GetById  true  "安全组ID"
// @Success   200   {object}  response.Response{msg=string}  "删除成功"
// @Router    /securityGroup/deleteSecurityGroup [delete]
func (a *SecurityGroupApi) DeleteSecurityGroup(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := securityGroupService.DeleteSecurityGroup(req.Uint()); err != nil {
		global.GVA_LOG.Error("删除失败!", zap.Error(err))
		response.FailWithMessage("删除失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// UpdateSecurityGroup 更新安全组
// @Tags      SecurityGroup
// @Security  ApiKeyAuth
// @Param     data  body      hostrule.SecurityGroup  true  "安全组ID, 名称, 描述"
// @Success   200   {object}  response.Response{msg=string}  "更新成功"
// @Router    /securityGroup/updateSecurityGroup [put]
func (a *SecurityGroupApi) UpdateSecurityGroup(c *gin.Context) {
	var sg hostrule.SecurityGroup
	if err := c.ShouldBindJSON(&sg); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := securityGroupService.UpdateSecurityGroup(sg); err != nil {
		global.GVA_LOG.Error("更新失败!", zap.Error(err))
		response.FailWithMessage("更新失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("更新成功", c)
}

// FindSecurityGroup 用id查询安全组
// @Tags      SecurityGroup
// @Security  ApiKeyAuth
// @Param     data  query     request.GetById  true  "安全组ID"
// @Success   200   {object}  response.Response{data=hostrule.SecurityGroup,msg=string}  "查询成功"
// @Router    /securityGroup/findSecurityGroup [get]
func (a *SecurityGroupApi) FindSecurityGroup(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	sg, err := securityGroupService.GetSecurityGroup(req.Uint())
	if err != nil {
		global.GVA_LOG.Error("查询失败!", zap.Error(err))
		response.FailWithMessage("查询失败:"+err.Error(), c)
		return
	}
	response.OkWithData(sg, c)
}

// GetSecurityGroupList 分页获取安全组列表，包含规则数和关联主机数
// @Tags      SecurityGroup
// @Security  ApiKeyAuth
// @Param     data  query     hostruleReq.SecurityGroupSearch  true  "页码, 每页大小, 关键字"
// @Success   200   {object}  response.Response{data=response.PageResult,msg=string}  "获取成功"
// @Router    /securityGroup/getSecurityGroupList [get]
func (a *SecurityGroupApi) GetSecurityGroupList(c *gin.Context) {
	var pageInfo hostruleReq.SecurityGroupSearch
	if err := c.ShouldBindQuery(&pageInfo); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	pageInfo.Normalize()
	list, total, err := securityGroupService.GetSecurityGroupInfoList(pageInfo)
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
