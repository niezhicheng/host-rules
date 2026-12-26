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

type ProjectGroupApi struct{}

// CreateProjectGroup 创建项目组
// @Tags      ProjectGroup
// @Security  ApiKeyAuth
// @Param     data  body      hostrule.ProjectGroup  true  "项目组名称"
// @Success   200   {object}  response.Response{data=hostrule.ProjectGroup,msg=string}  "创建成功"
// @Router    /projectGroup/createProjectGroup [post]
func (a *ProjectGroupApi) CreateProjectGroup(c *gin.Context) {
	var group hostrule.ProjectGroup
	if err := c.ShouldBindJSON(&group); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := projectGroupService.CreateProjectGroup(&group); err != nil {
		global.GVA_LOG.Error("创建失败!", zap.Error(err))
		response.FailWithMessage("创建失败:"+err.Error(), c)
		return
	}
	response.OkWithDetailed(group, "创建成功", c)
}

// DeleteProjectGroup 删除项目组
// @Tags      ProjectGroup
// @Security  ApiKeyAuth
// @Param     data  body      request.GetById  true  "项目组ID"
// @Success   200   {object}  response.Response{msg=string}  "删除成功"
// @Router    /projectGroup/deleteProjectGroup [delete]
func (a *ProjectGroupApi) DeleteProjectGroup(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := projectGroupService.DeleteProjectGroup(req.Uint()); err != nil {
		global.GVA_LOG.Error("删除失败!", zap.Error(err))
		response.FailWithMessage("删除失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("删除成功", c)
}

// UpdateProjectGroup 更新项目组
// @Tags      ProjectGroup
// @Security  ApiKeyAuth
// @Param     data  body      hostrule.ProjectGroup  true  "项目组ID, 名称"
// @Success   200   {object}  response.Response{msg=string}  "更新成功"
// @Router    /projectGroup/updateProjectGroup [put]
func (a *ProjectGroupApi) UpdateProjectGroup(c *gin.Context) {
	var group hostrule.ProjectGroup
	if err := c.ShouldBindJSON(&group); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := projectGroupService.UpdateProjectGroup(group); err != nil {
		global.GVA_LOG.Error("更新失败!", zap.Error(err))
		response.FailWithMessage("更新失败:"+err.Error(), c)
		return
	}
	response.OkWithMessage("更新成功", c)
}

// FindProjectGroup 用id查询项目组
// @Tags      ProjectGroup
// @Security  ApiKeyAuth
// @Param     data  query     request.GetById  true  "项目组ID"
// @Success   200   {object}  response.Response{data=hostrule.ProjectGroup,msg=string}  "查询成功"
// @Router    /projectGroup/findProjectGroup [get]
func (a *ProjectGroupApi) FindProjectGroup(c *gin.Context) {
	var req request.GetById
	if err := c.ShouldBindQuery(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	group, err := projectGroupService.GetProjectGroup(req.Uint())
	if err != nil {
		global.GVA_LOG.Error("查询失败!", zap.Error(err))
		response.FailWithMessage("查询失败:"+err.Error(), c)
		return
	}
	response.OkWithData(group, c)
}

// GetProjectGroupList 分页获取项目组列表
// @Tags      ProjectGroup
// @Security  ApiKeyAuth
// @Param     data  query     hostruleReq.ProjectGroupSearch  true  "页码, 每页大小, 关键字"
// @Success   200   {object}  response.Response{data=response.PageResult,msg=string}  "获取成功"
// @Router    /projectGroup/getProjectGroupList [get]
func (a *ProjectGroupApi) GetProjectGroupList(c *gin.Context) {
	var pageInfo hostruleReq.ProjectGroupSearch
	if err := c.ShouldBindQuery(&pageInfo); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	pageInfo.Normalize()
	list, total, err := projectGroupService.GetProjectGroupInfoList(pageInfo)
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
