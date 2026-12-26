package system

import (
	"errors"

	"hostrules/server/global"
	"hostrules/server/model/common/response"
	systemReq "hostrules/server/model/system/request"
	systemService "hostrules/server/service/system"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type BaseApi struct{}

// Login 管理员登录
// @Tags     Base
// @Summary  用户登录
// @Param    data  body      systemReq.Login                                     true  "用户名, 密码"
// @Success  200   {object}  response.Response{data=systemRes.LoginResponse,msg=string}  "返回包括用户信息, token, 过期时间"
// @Router   /base/login [post]
func (b *BaseApi) Login(c *gin.Context) {
	var l systemReq.Login
	if err := c.ShouldBindJSON(&l); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	res, err := userService.Login(l)
	if err != nil {
		if !errors.Is(err, systemService.ErrCredentials) {
			global.GVA_LOG.Error("登陆失败!", zap.Error(err))
		}
		response.FailWithMessage(err.Error(), c)
		return
	}
	c.Header("Cache-Control", "no-store")
	response.OkWithDetailed(res, "登录成功", c)
}

// Health 健康检查
// @Tags     Base
// @Router   /health [get]
func (b *BaseApi) Health(c *gin.Context) {
	response.OkWithData(gin.H{"status": "ok"}, c)
}
