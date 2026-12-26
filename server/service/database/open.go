package database

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"hostrules/server/config"
	"hostrules/server/model/hostrule"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openDatabase(cfg config.Server) (*gorm.DB, error) {
	switch cfg.System.DbType {
	case "", "sqlite":
		if cfg.Sqlite.Dbname == "" {
			return nil, fmt.Errorf("sqlite.db-name 不能为空")
		}
		if err := os.MkdirAll(filepath.Clean(cfg.Sqlite.Path), 0700); err != nil {
			return nil, err
		}
		return openGorm(sqlite.Open(cfg.Sqlite.Dsn()), cfg.Sqlite.GeneralDB, 1)
	case "mysql":
		if cfg.Mysql.Dbname == "" {
			return nil, fmt.Errorf("mysql.db-name 不能为空")
		}
		return openGorm(mysql.New(mysql.Config{DSN: cfg.Mysql.Dsn(), DefaultStringSize: 191}), cfg.Mysql.GeneralDB, cfg.Mysql.MaxOpenConns)
	case "pgsql":
		if cfg.Pgsql.Dbname == "" {
			return nil, fmt.Errorf("pgsql.db-name 不能为空")
		}
		return openGorm(postgres.New(postgres.Config{DSN: cfg.Pgsql.Dsn()}), cfg.Pgsql.GeneralDB, cfg.Pgsql.MaxOpenConns)
	default:
		return nil, fmt.Errorf("system.db-type 只支持 sqlite、mysql、pgsql")
	}
}

func openGorm(dialector gorm.Dialector, c config.GeneralDB, maxOpen int) (*gorm.DB, error) {
	db, err := gorm.Open(dialector, &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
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
		sqlDB.Close()
		return nil, err
	}
	return db, nil
}

func migrateSchema(db *gorm.DB) error {
	if err := db.SetupJoinTable(&hostrule.Host{}, "SecurityGroups", &hostrule.HostSecurityGroup{}); err != nil {
		return err
	}
	return db.AutoMigrate(
		hostrule.ProjectGroup{},
		hostrule.Host{},
		hostrule.SecurityGroup{},
		hostrule.SecurityRule{},
		hostrule.HostRule{},
		hostrule.HostSecurityGroup{},
		hostrule.HostProtection{},
		hostrule.SSHHostKey{},
		hostrule.PolicyRevision{},
	)
}
