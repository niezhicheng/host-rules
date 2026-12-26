package config

import "go.uber.org/zap/zapcore"

type Zap struct {
	Level  string `mapstructure:"level" json:"level" yaml:"level"`    // debug、info、warn、error
	Format string `mapstructure:"format" json:"format" yaml:"format"` // console 或 json
}

func (z Zap) ZapLevel() zapcore.Level {
	level, err := zapcore.ParseLevel(z.Level)
	if err != nil {
		return zapcore.InfoLevel
	}
	return level
}
