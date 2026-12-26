package core

import (
	"os"

	"hostrules/server/global"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Zap logs to stdout; systemd collects the output into the journal.
func Zap() *zap.Logger {
	c := global.GVA_CONFIG.Zap
	encoderConfig := zap.NewProductionEncoderConfig()
	encoderConfig.EncodeTime = zapcore.TimeEncoderOfLayout("2006-01-02 15:04:05.000")
	var encoder zapcore.Encoder
	if c.Format == "json" {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	} else {
		encoderConfig.EncodeLevel = zapcore.CapitalLevelEncoder
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	}
	core := zapcore.NewCore(encoder, zapcore.Lock(os.Stdout), c.ZapLevel())
	return zap.New(core, zap.AddCaller())
}
