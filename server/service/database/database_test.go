package database

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hostrules/server/config"
	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	systemReq "hostrules/server/model/system/request"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

func TestSwitchCopiesSQLiteAndRequiresOverwrite(t *testing.T) {
	openTestDB(t)
	t.Setenv("HOSTRULE_DATABASE_SETTINGS", filepath.Join(t.TempDir(), "database.yaml"))
	settingsPath = ""

	original := global.GVA_CONFIG.Sqlite.Dbname
	host := hostrule.Host{AgentID: "linux-switch", Platform: "linux"}
	if err := global.GVA_DB.Create(&host).Error; err != nil {
		t.Fatal(err)
	}

	target := systemReq.DatabaseSwitch{
		DbType: "sqlite",
		Path:   global.GVA_CONFIG.Sqlite.Path,
		DbName: "hostrules_next",
	}
	var service DatabaseService
	if err := service.Test(target); err != nil {
		t.Fatal(err)
	}
	if err := service.Switch(target); err != nil {
		t.Fatal(err)
	}
	if global.GVA_CONFIG.Sqlite.Dbname != "hostrules_next" {
		t.Fatalf("config db name = %s", global.GVA_CONFIG.Sqlite.Dbname)
	}

	db := openConfig(t, global.GVA_CONFIG)
	var copied hostrule.Host
	if err := db.Where("agent_id = ?", "linux-switch").First(&copied).Error; err != nil {
		t.Fatal(err)
	}
	closeGorm(db)

	global.GVA_DB = openConfig(t, global.GVA_CONFIG)
	back := systemReq.DatabaseSwitch{DbType: "sqlite", Path: global.GVA_CONFIG.Sqlite.Path, DbName: original}
	if err := service.Switch(back); err == nil || err.Error() != "目标数据库已有数据，确认覆盖后再切换" {
		t.Fatalf("expected overwrite error, got %v", err)
	}
	back.Overwrite = true
	if err := service.Switch(back); err != nil {
		t.Fatal(err)
	}
	if global.GVA_CONFIG.Sqlite.Dbname != original {
		t.Fatalf("switched back to %s", global.GVA_CONFIG.Sqlite.Dbname)
	}
}

func TestApplyDatabaseSettingsOverridesConfig(t *testing.T) {
	global.GVA_LOG = zap.NewNop()
	global.GVA_CONFIG = config.Server{System: config.System{DbType: "sqlite"}, Sqlite: config.Sqlite{GeneralDB: config.GeneralDB{Path: t.TempDir(), Dbname: "hostrules"}}}
	path := filepath.Join(t.TempDir(), "database.yaml")
	t.Setenv("HOSTRULE_DATABASE_SETTINGS", path)
	settingsPath = ""
	content := "system:\n  db-type: sqlite\nsqlite:\n  path: /tmp/host-rules\n  db-name: switched\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ApplyDatabaseSettings(); err != nil {
		t.Fatal(err)
	}
	if global.GVA_CONFIG.System.DbType != "sqlite" || global.GVA_CONFIG.Sqlite.Dbname != "switched" || global.GVA_CONFIG.Sqlite.Path != "/tmp/host-rules" {
		t.Fatalf("settings not applied: %+v", global.GVA_CONFIG.Sqlite)
	}
}

func TestTargetConfigRejectsInvalidName(t *testing.T) {
	global.GVA_CONFIG = config.Server{Sqlite: config.Sqlite{GeneralDB: config.GeneralDB{Path: t.TempDir(), Dbname: "hostrules"}}}
	_, err := DatabaseService{}.targetConfig(systemReq.DatabaseSwitch{DbType: "sqlite", Path: t.TempDir(), DbName: "bad-name"})
	if err == nil || !strings.Contains(err.Error(), "库名") {
		t.Fatalf("invalid name: %v", err)
	}
}

func openTestDB(t *testing.T) {
	t.Helper()
	global.GVA_LOG = zap.NewNop()
	dir := t.TempDir()
	global.GVA_CONFIG = config.Server{
		System: config.System{DbType: "sqlite"},
		Sqlite: config.Sqlite{GeneralDB: config.GeneralDB{
			Path: dir, Dbname: "hostrules", Config: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)",
		}},
		Mysql: config.Mysql{GeneralDB: config.GeneralDB{Path: "127.0.0.1", Port: "3306", Dbname: "hostrules", Username: "root"}},
		Pgsql: config.Pgsql{GeneralDB: config.GeneralDB{Path: "127.0.0.1", Port: "5432", Dbname: "hostrules", Username: "postgres"}},
	}
	db := openConfig(t, global.GVA_CONFIG)
	if err := migrateSchema(db); err != nil {
		t.Fatal(err)
	}
	global.GVA_DB = db
}

func openConfig(t *testing.T, cfg config.Server) *gorm.DB {
	t.Helper()
	db, err := openDatabase(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeGorm(db) })
	return db
}

func closeGorm(db *gorm.DB) {
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.Close()
	}
}
