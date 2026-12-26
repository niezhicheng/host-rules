// Package testdb opens a temporary SQLite database configured like a real control plane.
package testdb

import (
	"strings"
	"testing"

	"hostrules/server/config"
	"hostrules/server/global"
	"hostrules/server/initialize"

	"go.uber.org/zap"
)

const AdminPassword = "test-admin-password-0123456789"

// OpenRaw sets the global config and database without creating tables.
func OpenRaw(t testing.TB) {
	t.Helper()
	global.GVA_LOG = zap.NewNop()
	global.GVA_CONFIG = config.Server{
		System: config.System{DbType: "sqlite"},
		Admin:  config.Admin{Username: "admin", Password: AdminPassword},
		Agent:  config.Agent{BinDir: t.TempDir()},
		Sqlite: config.Sqlite{GeneralDB: config.GeneralDB{
			Path: t.TempDir(), Dbname: strings.NewReplacer("/", "_", " ", "_").Replace(t.Name()),
			Config: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)", LogMode: "silent",
		}},
	}
	db, err := initialize.Gorm()
	if err != nil {
		t.Fatal(err)
	}
	global.GVA_DB = db
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
}

// Open also creates the tables and initial data, as the server does on startup.
func Open(t testing.TB) {
	t.Helper()
	OpenRaw(t)
	if err := initialize.RegisterTables(); err != nil {
		t.Fatal(err)
	}
	if err := initialize.InitData(); err != nil {
		t.Fatal(err)
	}
}
