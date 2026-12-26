package main

import (
	"errors"
	"log"
	"os"
	"syscall"

	"hostrules/server/core"
	"hostrules/server/global"
	"hostrules/server/initialize"
	"hostrules/server/service/database"

	"go.uber.org/zap"
)

func main() {
	vp, err := core.Viper()
	if err != nil {
		log.Fatal(err)
	}
	global.GVA_VP = vp
	if err := database.ApplyDatabaseSettings(); err != nil {
		log.Fatal(err)
	}
	global.GVA_LOG = core.Zap()
	zap.ReplaceGlobals(global.GVA_LOG)
	defer global.GVA_LOG.Sync()

	global.GVA_DB, err = initialize.Gorm()
	if err != nil {
		global.GVA_LOG.Fatal("连接数据库失败", zap.Error(err))
	}
	db, _ := global.GVA_DB.DB()
	defer db.Close()
	if err := initialize.RegisterTables(); err != nil {
		global.GVA_LOG.Fatal("初始化数据表失败", zap.Error(err))
	}
	if err := initialize.InitData(); err != nil {
		global.GVA_LOG.Fatal("初始化数据失败", zap.Error(err))
	}
	if err := core.RunServer(); err != nil {
		if errors.Is(err, core.ErrRestart) {
			exe, exeErr := os.Executable()
			if exeErr != nil {
				global.GVA_LOG.Fatal("restart failed", zap.Error(exeErr))
			}
			if execErr := syscall.Exec(exe, os.Args, os.Environ()); execErr != nil {
				global.GVA_LOG.Fatal("restart failed", zap.Error(execErr))
			}
		}
		global.GVA_LOG.Error("server stopped", zap.Error(err))
	}
}
