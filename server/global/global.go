package global

import (
	"hostrules/server/config"

	"github.com/spf13/viper"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

var (
	GVA_DB     *gorm.DB
	GVA_CONFIG config.Server
	GVA_VP     *viper.Viper
	GVA_LOG    *zap.Logger
)

var restart = make(chan struct{}, 1)

// RequestRestart asks the running server to shut down so the process can start again.
func RequestRestart() {
	select {
	case restart <- struct{}{}:
	default:
	}
}

// RestartRequested is closed or signaled when RequestRestart has been called.
func RestartSignal() <-chan struct{} {
	return restart
}
