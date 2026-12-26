package initialize

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"hostrules/server/config"
	"hostrules/server/global"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Gorm opens the database selected by system.db-type.
func Gorm() (*gorm.DB, error) {
	return OpenDatabase(global.GVA_CONFIG)
}

// OpenDatabase opens the database described by cfg without changing the process config.
func OpenDatabase(cfg config.Server) (*gorm.DB, error) {
	switch cfg.System.DbType {
	case "", "sqlite":
		return openSqlite(cfg.Sqlite)
	case "mysql":
		if cfg.Mysql.Dbname == "" {
			return nil, fmt.Errorf("mysql.db-name 不能为空")
		}
		return openMysql(cfg.Mysql)
	case "pgsql":
		if cfg.Pgsql.Dbname == "" {
			return nil, fmt.Errorf("pgsql.db-name 不能为空")
		}
		return openPgSql(cfg.Pgsql)
	default:
		return nil, fmt.Errorf("system.db-type 只支持 sqlite、mysql、pgsql")
	}
}

func GormSqlite() (*gorm.DB, error) {
	return openSqlite(global.GVA_CONFIG.Sqlite)
}

func GormMysql() (*gorm.DB, error) {
	if global.GVA_CONFIG.Mysql.Dbname == "" {
		return nil, fmt.Errorf("mysql.db-name 不能为空")
	}
	return openMysql(global.GVA_CONFIG.Mysql)
}

func GormPgSql() (*gorm.DB, error) {
	return openPgSql(global.GVA_CONFIG.Pgsql)
}

func openSqlite(s config.Sqlite) (*gorm.DB, error) {
	if s.Dbname == "" {
		return nil, fmt.Errorf("sqlite.db-name 不能为空")
	}
	if err := os.MkdirAll(filepath.Clean(s.Path), 0700); err != nil {
		return nil, err
	}
	// SQLite allows one writer; a single connection avoids "database is locked" errors.
	return open(sqlite.Open(s.Dsn()), s.GeneralDB, 1)
}

func openMysql(m config.Mysql) (*gorm.DB, error) {
	return open(mysql.New(mysql.Config{DSN: m.Dsn(), DefaultStringSize: 191}), m.GeneralDB, m.MaxOpenConns)
}

func openPgSql(p config.Pgsql) (*gorm.DB, error) {
	if p.Dbname == "" {
		return nil, fmt.Errorf("pgsql.db-name 不能为空")
	}
	return open(postgres.New(postgres.Config{DSN: p.Dsn()}), p.GeneralDB, p.MaxOpenConns)
}

func open(dialector gorm.Dialector, c config.GeneralDB, maxOpen int) (*gorm.DB, error) {
	db, err := gorm.Open(dialector, &gorm.Config{Logger: logger.Default.LogMode(logLevel(c.LogMode))})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	if maxOpen > 0 {
		sqlDB.SetMaxOpenConns(maxOpen)
	}
	if c.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(c.MaxIdleConns)
	}
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	if err := sqlDB.Ping(); err != nil {
		return nil, err
	}
	return db, nil
}

func logLevel(mode string) logger.LogLevel {
	switch mode {
	case "silent":
		return logger.Silent
	case "error":
		return logger.Error
	case "info":
		return logger.Info
	default:
		return logger.Warn
	}
}
