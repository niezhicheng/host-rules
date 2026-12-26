package core

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"hostrules/server/global"

	"github.com/spf13/viper"
)

const (
	ConfigEnv     = "HOSTRULE_CONFIG"
	ConfigDefault = "config.yaml"
)

var defaults = map[string]any{
	"system.addr":          "127.0.0.1:8080",
	"system.db-type":       "sqlite",
	"system.web-dir":       "",
	"system.tls-cert":      "",
	"system.tls-key":       "",
	"admin.username":       "admin",
	"admin.password":       "",
	"agent.bin-dir":        "bin",
	"agent.ca":             "",
	"agent.identity-ca":    "",
	"agent.identity-key":   "",
	"zap.level":            "info",
	"zap.format":           "console",
	"sqlite.path":          "data",
	"sqlite.db-name":       "hostrules",
	"sqlite.config":        "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)",
	"sqlite.log-mode":      "warn",
	"mysql.path":           "127.0.0.1",
	"mysql.port":           "3306",
	"mysql.config":         "charset=utf8mb4&parseTime=True&loc=Local",
	"mysql.db-name":        "hostrules",
	"mysql.username":       "root",
	"mysql.password":       "",
	"mysql.max-idle-conns": 10,
	"mysql.max-open-conns": 50,
	"mysql.log-mode":       "warn",
	"pgsql.path":           "127.0.0.1",
	"pgsql.port":           "5432",
	"pgsql.config":         "sslmode=disable",
	"pgsql.db-name":        "hostrules",
	"pgsql.username":       "postgres",
	"pgsql.password":       "",
	"pgsql.max-idle-conns": 10,
	"pgsql.max-open-conns": 50,
	"pgsql.log-mode":       "warn",
}

// Viper loads the config file chosen by -c, HOSTRULE_CONFIG or config.yaml.
// Every key can be overridden by an environment variable, e.g. admin.password by HOSTRULE_ADMIN_PASSWORD.
func Viper() (*viper.Viper, error) {
	var file string
	flag.StringVar(&file, "c", "", "配置文件路径")
	flag.Parse()
	if file == "" {
		file = os.Getenv(ConfigEnv)
	}
	if file == "" {
		file = ConfigDefault
	}
	v := viper.New()
	for key, value := range defaults {
		v.SetDefault(key, value)
	}
	v.SetConfigFile(file)
	v.SetConfigType("yaml")
	v.SetEnvPrefix("HOSTRULE")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()
	if err := v.ReadInConfig(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取配置文件 %s: %w", file, err)
	}
	if err := v.Unmarshal(&global.GVA_CONFIG); err != nil {
		return nil, fmt.Errorf("解析配置文件: %w", err)
	}
	if err := validate(); err != nil {
		return nil, err
	}
	return v, nil
}

func validate() error {
	c := global.GVA_CONFIG
	if password := c.Admin.Password; len(password) < 24 || len(password) > 512 || strings.TrimSpace(password) != password {
		return errors.New("admin.password（或 HOSTRULE_ADMIN_PASSWORD）须为 24 到 512 字节，且首尾无空白")
	}
	if c.Admin.Username == "" {
		return errors.New("admin.username 不能为空")
	}
	if (c.System.TLSCert == "") != (c.System.TLSKey == "") {
		return errors.New("system.tls-cert 和 system.tls-key 须同时设置")
	}
	if (c.Agent.IdentityCA == "") != (c.Agent.IdentityKey == "") {
		return errors.New("agent.identity-ca 和 agent.identity-key 须同时设置")
	}
	if c.System.TLSCert != "" && c.Agent.IdentityCA == "" {
		return errors.New("启用 HTTPS 时须设置 agent.identity-ca 和 agent.identity-key")
	}
	if c.System.WebDir != "" {
		if _, err := os.Stat(c.System.WebDir + "/index.html"); err != nil {
			return fmt.Errorf("读取管理页面: %w", err)
		}
	}
	return nil
}
