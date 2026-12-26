package config

type System struct {
	Addr    string `mapstructure:"addr" json:"addr" yaml:"addr"`             // 监听地址
	DbType  string `mapstructure:"db-type" json:"db-type" yaml:"db-type"`    // sqlite、mysql 或 pgsql
	WebDir  string `mapstructure:"web-dir" json:"web-dir" yaml:"web-dir"`    // 前端构建目录，留空则不托管页面
	TLSCert string `mapstructure:"tls-cert" json:"tls-cert" yaml:"tls-cert"` // HTTPS 证书
	TLSKey  string `mapstructure:"tls-key" json:"tls-key" yaml:"tls-key"`    // HTTPS 私钥
}

type Admin struct {
	Username string `mapstructure:"username" json:"username" yaml:"username"`
	Password string `mapstructure:"password" json:"password" yaml:"password"`
}

type Agent struct {
	BinDir      string `mapstructure:"bin-dir" json:"bin-dir" yaml:"bin-dir"`                // Agent 二进制目录
	CA          string `mapstructure:"ca" json:"ca" yaml:"ca"`                               // 下发给 Agent 的控制面 CA 证书
	IdentityCA  string `mapstructure:"identity-ca" json:"identity-ca" yaml:"identity-ca"`    // 签发 Agent 客户端证书的 CA
	IdentityKey string `mapstructure:"identity-key" json:"identity-key" yaml:"identity-key"` // Agent 身份 CA 私钥
}
