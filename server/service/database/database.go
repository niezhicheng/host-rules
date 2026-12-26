package database

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"hostrules/server/config"
	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	systemReq "hostrules/server/model/system/request"
	systemRes "hostrules/server/model/system/response"

	_ "github.com/go-sql-driver/mysql"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
)

var (
	dbNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	hostPattern   = regexp.MustCompile(`^[A-Za-z0-9._:-]+$`)
	userPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	portPattern   = regexp.MustCompile(`^[0-9]{1,5}$`)

	settingsMu   sync.Mutex
	settingsPath string
	switchMu     sync.Mutex
)

type databaseFile struct {
	System struct {
		DbType string `yaml:"db-type"`
	} `yaml:"system"`
	Sqlite savedEndpoint `yaml:"sqlite"`
	Mysql  savedEndpoint `yaml:"mysql"`
	Pgsql  savedEndpoint `yaml:"pgsql"`
}

type savedEndpoint struct {
	Path     string `yaml:"path"`
	Port     string `yaml:"port,omitempty"`
	DbName   string `yaml:"db-name"`
	Username string `yaml:"username,omitempty"`
	Password string `yaml:"password,omitempty"`
}

// ApplyDatabaseSettings loads the database choice saved by the settings page.
// The settings file overrides environment variables, so a switch survives restart.
func ApplyDatabaseSettings() error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	settingsPath = resolveSettingsPath()
	raw, err := os.ReadFile(settingsPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取数据库设置: %w", err)
	}
	var saved databaseFile
	if err := yaml.Unmarshal(raw, &saved); err != nil {
		return fmt.Errorf("解析数据库设置: %w", err)
	}
	applySaved(saved)
	return nil
}

func resolveSettingsPath() string {
	if path := strings.TrimSpace(os.Getenv("HOSTRULE_DATABASE_SETTINGS")); path != "" {
		return path
	}
	dir := global.GVA_CONFIG.Sqlite.Path
	if dir == "" {
		dir = "data"
	}
	return filepath.Join(dir, "database.yaml")
}

func applySaved(saved databaseFile) {
	if saved.System.DbType != "" {
		global.GVA_CONFIG.System.DbType = saved.System.DbType
	}
	applyEndpoint(&global.GVA_CONFIG.Sqlite.GeneralDB, saved.Sqlite, false)
	applyEndpoint(&global.GVA_CONFIG.Mysql.GeneralDB, saved.Mysql, true)
	applyEndpoint(&global.GVA_CONFIG.Pgsql.GeneralDB, saved.Pgsql, true)
}

func applyEndpoint(dst *config.GeneralDB, src savedEndpoint, network bool) {
	if src.Path != "" {
		dst.Path = src.Path
	}
	if src.DbName != "" {
		dst.Dbname = src.DbName
	}
	if !network {
		return
	}
	if src.Port != "" {
		dst.Port = src.Port
	}
	if src.Username != "" {
		dst.Username = src.Username
	}
	if src.Password != "" {
		dst.Password = src.Password
	}
}

// DatabaseService reads and switches the control-plane database.
type DatabaseService struct{}

func (DatabaseService) Current() systemRes.DatabaseSettings {
	cfg := global.GVA_CONFIG
	dbType := cfg.System.DbType
	if dbType == "" {
		dbType = "sqlite"
	}
	return systemRes.DatabaseSettings{
		DbType: dbType,
		Sqlite: systemRes.DatabaseEndpoint{Path: cfg.Sqlite.Path, DbName: cfg.Sqlite.Dbname},
		Mysql: systemRes.DatabaseEndpoint{
			Path: cfg.Mysql.Path, Port: cfg.Mysql.Port, DbName: cfg.Mysql.Dbname,
			Username: cfg.Mysql.Username, PasswordSet: cfg.Mysql.Password != "",
		},
		Pgsql: systemRes.DatabaseEndpoint{
			Path: cfg.Pgsql.Path, Port: cfg.Pgsql.Port, DbName: cfg.Pgsql.Dbname,
			Username: cfg.Pgsql.Username, PasswordSet: cfg.Pgsql.Password != "",
		},
	}
}

func (s DatabaseService) Test(req systemReq.DatabaseSwitch) error {
	target, err := s.targetConfig(req)
	if err != nil {
		return err
	}
	if err := ensureDatabase(target); err != nil {
		global.GVA_LOG.Warn("database test failed", zap.Error(err))
		return errors.New("无法连接数据库，请检查地址、端口、库名和账号")
	}
	db, err := openDatabase(target)
	if err != nil {
		global.GVA_LOG.Warn("database test failed", zap.Error(err))
		return errors.New("无法连接数据库，请检查地址、端口、库名和账号")
	}
	sqlDB, err := db.DB()
	if err == nil {
		sqlDB.Close()
	}
	return nil
}

// Switch copies the current data to the target database, saves the choice and asks the process to restart.
func (s DatabaseService) Switch(req systemReq.DatabaseSwitch) error {
	if !switchMu.TryLock() {
		return errors.New("正在切换数据库")
	}
	defer switchMu.Unlock()

	target, err := s.targetConfig(req)
	if err != nil {
		return err
	}
	if sameDatabase(global.GVA_CONFIG, target) {
		return errors.New("当前已经在使用该数据库")
	}
	if err := ensureDatabase(target); err != nil {
		global.GVA_LOG.Warn("database switch failed", zap.Error(err))
		return errors.New("无法连接目标数据库，请检查地址、端口、库名和账号")
	}
	dst, err := openDatabase(target)
	if err != nil {
		global.GVA_LOG.Warn("database switch failed", zap.Error(err))
		return errors.New("无法连接目标数据库，请检查地址、端口、库名和账号")
	}
	defer closeDB(dst)

	if err := migrateSchema(dst); err != nil {
		return fmt.Errorf("初始化目标数据库失败: %w", err)
	}
	occupied, err := databaseOccupied(dst)
	if err != nil {
		return err
	}
	if occupied && !req.Overwrite {
		return errors.New("目标数据库已有数据，确认覆盖后再切换")
	}
	if err := copyDatabase(global.GVA_DB, dst, occupied); err != nil {
		return err
	}
	if err := saveSettings(target); err != nil {
		return err
	}
	applySaved(snapshot(target))
	return nil
}

func (s DatabaseService) targetConfig(req systemReq.DatabaseSwitch) (config.Server, error) {
	cfg := global.GVA_CONFIG
	switch req.DbType {
	case "sqlite", "mysql", "pgsql":
		cfg.System.DbType = req.DbType
	default:
		return cfg, errors.New("数据库类型只支持 sqlite、mysql、pgsql")
	}
	switch req.DbType {
	case "sqlite":
		path := strings.TrimSpace(req.Path)
		name := strings.TrimSpace(req.DbName)
		if path == "" || strings.Contains(path, "..") {
			return cfg, errors.New("请填写 SQLite 数据库目录")
		}
		if !dbNamePattern.MatchString(name) {
			return cfg, errors.New("SQLite 库名只能包含字母、数字和下划线")
		}
		cfg.Sqlite.Path = path
		cfg.Sqlite.Dbname = name
	case "mysql", "pgsql":
		endpoint := &cfg.Mysql.GeneralDB
		savedPassword := global.GVA_CONFIG.Mysql.Password
		if req.DbType == "pgsql" {
			endpoint = &cfg.Pgsql.GeneralDB
			savedPassword = global.GVA_CONFIG.Pgsql.Password
		}
		host := strings.TrimSpace(req.Path)
		port := strings.TrimSpace(req.Port)
		name := strings.TrimSpace(req.DbName)
		user := strings.TrimSpace(req.Username)
		if !hostPattern.MatchString(host) {
			return cfg, errors.New("请填写数据库地址")
		}
		if !portPattern.MatchString(port) || port == "0" {
			return cfg, errors.New("请填写数据库端口")
		}
		if !dbNamePattern.MatchString(name) {
			return cfg, errors.New("库名只能包含字母、数字和下划线")
		}
		if !userPattern.MatchString(user) {
			return cfg, errors.New("请填写数据库账号")
		}
		endpoint.Path, endpoint.Port, endpoint.Dbname, endpoint.Username = host, port, name, user
		if req.Password != "" {
			endpoint.Password = req.Password
		} else {
			endpoint.Password = savedPassword
		}
	}
	return cfg, nil
}

func sameDatabase(current, target config.Server) bool {
	left, right := current.System.DbType, target.System.DbType
	if left == "" {
		left = "sqlite"
	}
	if left != right {
		return false
	}
	switch left {
	case "sqlite":
		return sameFile(sqliteFile(current.Sqlite), sqliteFile(target.Sqlite))
	case "mysql":
		return current.Mysql.Path == target.Mysql.Path && current.Mysql.Port == target.Mysql.Port && current.Mysql.Dbname == target.Mysql.Dbname
	default:
		return current.Pgsql.Path == target.Pgsql.Path && current.Pgsql.Port == target.Pgsql.Port && current.Pgsql.Dbname == target.Pgsql.Dbname
	}
}

func sqliteFile(s config.Sqlite) string {
	return filepath.Clean(filepath.Join(s.Path, s.Dbname+".db"))
}

func sameFile(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return a == b
	}
	return absA == absB
}

func ensureDatabase(cfg config.Server) error {
	switch cfg.System.DbType {
	case "sqlite":
		return os.MkdirAll(filepath.Clean(cfg.Sqlite.Path), 0700)
	case "mysql":
		admin := cfg.Mysql
		admin.Dbname = ""
		conn, err := sql.Open("mysql", admin.Dsn())
		if err != nil {
			return err
		}
		defer conn.Close()
		if err := conn.Ping(); err != nil {
			return err
		}
		_, err = conn.Exec("CREATE DATABASE IF NOT EXISTS `" + cfg.Mysql.Dbname + "` CHARACTER SET utf8mb4")
		return err
	case "pgsql":
		admin := cfg.Pgsql
		admin.Dbname = "postgres"
		db, err := openDatabase(config.Server{System: config.System{DbType: "pgsql"}, Pgsql: admin})
		if err != nil {
			return err
		}
		defer closeDB(db)
		var exists bool
		if err := db.Raw("SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = ?)", cfg.Pgsql.Dbname).Scan(&exists).Error; err != nil {
			return err
		}
		if exists {
			return nil
		}
		return db.Exec(`CREATE DATABASE "` + cfg.Pgsql.Dbname + `"`).Error
	default:
		return errors.New("数据库类型只支持 sqlite、mysql、pgsql")
	}
}

func databaseOccupied(db *gorm.DB) (bool, error) {
	for _, model := range dataModels() {
		var count int64
		if err := db.Unscoped().Model(model).Count(&count).Error; err != nil {
			return false, err
		}
		if count > 0 {
			return true, nil
		}
	}
	return false, nil
}

func copyDatabase(src, dst *gorm.DB, replace bool) error {
	return src.Transaction(func(tx *gorm.DB) error {
		return dst.Transaction(func(out *gorm.DB) error {
			if replace {
				if err := clearDatabase(out); err != nil {
					return err
				}
			}
			for _, model := range dataModels() {
				if err := copyModel(tx, out, model); err != nil {
					return err
				}
			}
			return resetSequences(out)
		})
	})
}

func dataModels() []any {
	return []any{
		&hostrule.ProjectGroup{},
		&hostrule.SecurityGroup{},
		&hostrule.Host{},
		&hostrule.SecurityRule{},
		&hostrule.HostRule{},
		&hostrule.HostSecurityGroup{},
		&hostrule.HostProtection{},
		&hostrule.SSHHostKey{},
		&hostrule.PolicyRevision{},
	}
}

func clearDatabase(db *gorm.DB) error {
	models := dataModels()
	for i := len(models) - 1; i >= 0; i-- {
		if err := db.Unscoped().Where("1 = 1").Delete(models[i]).Error; err != nil {
			return err
		}
	}
	return nil
}

func copyModel(src, dst *gorm.DB, model any) error {
	switch model.(type) {
	case *hostrule.ProjectGroup:
		return copyRows[hostrule.ProjectGroup](src, dst)
	case *hostrule.SecurityGroup:
		return copyRows[hostrule.SecurityGroup](src, dst)
	case *hostrule.Host:
		return copyRows[hostrule.Host](src, dst)
	case *hostrule.SecurityRule:
		return copyRows[hostrule.SecurityRule](src, dst)
	case *hostrule.HostRule:
		return copyRows[hostrule.HostRule](src, dst)
	case *hostrule.HostSecurityGroup:
		return copyRows[hostrule.HostSecurityGroup](src, dst)
	case *hostrule.HostProtection:
		return copyRows[hostrule.HostProtection](src, dst)
	case *hostrule.SSHHostKey:
		return copyRows[hostrule.SSHHostKey](src, dst)
	case *hostrule.PolicyRevision:
		return copyRows[hostrule.PolicyRevision](src, dst)
	default:
		return errors.New("未知数据表")
	}
}

func copyRows[T any](src, dst *gorm.DB) error {
	var rows []T
	if err := src.Unscoped().Find(&rows).Error; err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	out := dst
	if _, ok := any(*new(T)).(hostrule.Host); ok {
		out = dst.Omit("SecurityGroups")
	}
	return out.CreateInBatches(rows, 100).Error
}

func resetSequences(db *gorm.DB) error {
	if db.Dialector.Name() != "postgres" {
		return nil
	}
	tables := []string{
		"hr_project_groups", "hr_security_groups", "hr_hosts", "hr_security_rules",
		"hr_host_rules", "hr_host_protections", "hr_ssh_host_keys", "hr_policy_revisions",
	}
	for _, table := range tables {
		stmt := fmt.Sprintf(
			`SELECT setval(pg_get_serial_sequence('%s', 'id'), COALESCE((SELECT MAX(id) FROM %s), 1), true)`,
			table, table,
		)
		if err := db.Exec(stmt).Error; err != nil {
			return err
		}
	}
	return nil
}

func saveSettings(cfg config.Server) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if settingsPath == "" {
		settingsPath = resolveSettingsPath()
	}
	saved := snapshot(cfg)
	raw, err := yaml.Marshal(saved)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0700); err != nil {
		return err
	}
	tmp := settingsPath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, settingsPath)
}

func snapshot(cfg config.Server) databaseFile {
	var saved databaseFile
	saved.System.DbType = cfg.System.DbType
	saved.Sqlite = savedEndpoint{Path: cfg.Sqlite.Path, DbName: cfg.Sqlite.Dbname}
	saved.Mysql = savedEndpoint{Path: cfg.Mysql.Path, Port: cfg.Mysql.Port, DbName: cfg.Mysql.Dbname, Username: cfg.Mysql.Username, Password: cfg.Mysql.Password}
	saved.Pgsql = savedEndpoint{Path: cfg.Pgsql.Path, Port: cfg.Pgsql.Port, DbName: cfg.Pgsql.Dbname, Username: cfg.Pgsql.Username, Password: cfg.Pgsql.Password}
	return saved
}

func closeDB(db *gorm.DB) {
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.Close()
	}
}
