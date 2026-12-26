package system

import (
	"time"

	"hostrules/server/global"
	"hostrules/server/model/common/response"
	systemReq "hostrules/server/model/system/request"
	"hostrules/server/service/database"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type DatabaseApi struct{}

var databaseService = database.DatabaseService{}

// GetDatabase 返回当前数据库设置
// @Tags     System
// @Security ApiKeyAuth
// @Router   /system/getDatabase [get]
func (d *DatabaseApi) GetDatabase(c *gin.Context) {
	response.OkWithDetailed(databaseService.Current(), "获取成功", c)
}

// TestDatabase 测试目标数据库连接
// @Tags     System
// @Security ApiKeyAuth
// @Router   /system/testDatabase [post]
func (d *DatabaseApi) TestDatabase(c *gin.Context) {
	var req systemReq.DatabaseSwitch
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := databaseService.Test(req); err != nil {
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithMessage("数据库连接成功", c)
}

// SwitchDatabase 复制当前数据并切换数据库
// @Tags     System
// @Security ApiKeyAuth
// @Router   /system/switchDatabase [post]
func (d *DatabaseApi) SwitchDatabase(c *gin.Context) {
	var req systemReq.DatabaseSwitch
	if err := c.ShouldBindJSON(&req); err != nil {
		response.FailWithMessage("请求参数无效", c)
		return
	}
	if err := databaseService.Switch(req); err != nil {
		global.GVA_LOG.Warn("switch database failed", zap.Error(err))
		response.FailWithMessage(err.Error(), c)
		return
	}
	response.OkWithDetailed(gin.H{"restarting": true}, "数据库已切换，控制面正在重启", c)
	go func() {
		time.Sleep(400 * time.Millisecond)
		global.RequestRestart()
	}()
}
