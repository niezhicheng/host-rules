package config

type Server struct {
	System System `mapstructure:"system" json:"system" yaml:"system"`
	Admin  Admin  `mapstructure:"admin" json:"admin" yaml:"admin"`
	Agent  Agent  `mapstructure:"agent" json:"agent" yaml:"agent"`
	Zap    Zap    `mapstructure:"zap" json:"zap" yaml:"zap"`
	Sqlite Sqlite `mapstructure:"sqlite" json:"sqlite" yaml:"sqlite"`
	Mysql  Mysql  `mapstructure:"mysql" json:"mysql" yaml:"mysql"`
	Pgsql  Pgsql  `mapstructure:"pgsql" json:"pgsql" yaml:"pgsql"`
}
