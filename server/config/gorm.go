package config

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
)

type GeneralDB struct {
	Path         string `mapstructure:"path" json:"path" yaml:"path"`
	Port         string `mapstructure:"port" json:"port" yaml:"port"`
	Config       string `mapstructure:"config" json:"config" yaml:"config"`
	Dbname       string `mapstructure:"db-name" json:"db-name" yaml:"db-name"`
	Username     string `mapstructure:"username" json:"username" yaml:"username"`
	Password     string `mapstructure:"password" json:"password" yaml:"password"`
	MaxIdleConns int    `mapstructure:"max-idle-conns" json:"max-idle-conns" yaml:"max-idle-conns"`
	MaxOpenConns int    `mapstructure:"max-open-conns" json:"max-open-conns" yaml:"max-open-conns"`
	LogMode      string `mapstructure:"log-mode" json:"log-mode" yaml:"log-mode"` // silent、error、warn、info
}

type Sqlite struct {
	GeneralDB `yaml:",inline" mapstructure:",squash"`
}

// Dsn returns the database file path; Path is the directory holding it.
func (s Sqlite) Dsn() string {
	dsn := filepath.Join(s.Path, s.Dbname+".db")
	if s.Config != "" {
		dsn += "?" + s.Config
	}
	return dsn
}

type Mysql struct {
	GeneralDB `yaml:",inline" mapstructure:",squash"`
}

func (m Mysql) Dsn() string {
	return fmt.Sprintf("%s:%s@tcp(%s)/%s?%s", m.Username, m.Password, net.JoinHostPort(m.Path, m.Port), m.Dbname, m.Config)
}

type Pgsql struct {
	GeneralDB `yaml:",inline" mapstructure:",squash"`
}

func (p Pgsql) Dsn() string {
	u := url.URL{Scheme: "postgres", User: url.UserPassword(p.Username, p.Password), Host: net.JoinHostPort(p.Path, p.Port), Path: "/" + p.Dbname, RawQuery: p.Config}
	return u.String()
}
