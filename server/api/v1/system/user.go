package system

import (
	"hostrules/server/middleware"
	"hostrules/server/model/common/response"

	"github.com/gin-gonic/gin"
)

type UserApi struct{}

// GetUserInfo 获取当前用户信息
// @Tags      SysUser
// @Security  ApiKeyAuth
// @Success   200  {object}  response.Response{data=systemRes.UserInfo,msg=string}  "获取用户信息"
// @Router    /user/getUserInfo [get]
func (u *UserApi) GetUserInfo(c *gin.Context) {
	response.OkWithDetailed(userService.GetUserInfo(), "获取成功", c)
}

// Logout 退出登录
// @Tags      SysUser
// @Security  ApiKeyAuth
// @Router    /user/logout [post]
func (u *UserApi) Logout(c *gin.Context) {
	userService.Logout(middleware.BearerToken(c))
	response.OkWithMessage("退出成功", c)
}
