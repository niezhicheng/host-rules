package initialize

import (
	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	"hostrules/server/service"
	hostruleService "hostrules/server/service/hostrule"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// MigrateSchema creates or updates the host-rules tables on db.
func MigrateSchema(db *gorm.DB) error {
	return autoMigrate(db)
}

func autoMigrate(db *gorm.DB) error {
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

// RegisterTables creates or updates every table. Data in tables from earlier versions is migrated first;
// back up the database before upgrading, since MySQL cannot roll back the schema change on failure.
func RegisterTables() error {
	db := global.GVA_DB
	legacy, err := loadLegacyData(db)
	if err != nil {
		return err
	}
	if legacy != nil {
		if err := db.Transaction(func(tx *gorm.DB) error { return migrateLegacy(tx, legacy, autoMigrate) }); err != nil {
			return err
		}
		global.GVA_LOG.Info("已迁移旧版数据表", zap.Int("hosts", len(legacy.hosts)), zap.Int("securityRules", len(legacy.rules)))
	}
	if err := autoMigrate(db); err != nil {
		return err
	}
	global.GVA_LOG.Info("register table success")
	return nil
}

// InitData creates the policy revision row and the default security group, and loads the agent CA.
func InitData() error {
	if err := global.GVA_DB.FirstOrCreate(&hostrule.PolicyRevision{ID: 1}).Error; err != nil {
		return err
	}
	group := service.ServiceGroupApp.HostruleServiceGroup
	if err := group.SecurityGroupService.EnsureDefaultSecurityGroup(); err != nil {
		return err
	}
	if err := group.DeployService.LoadAgentCA(global.GVA_CONFIG.Agent.CA); err != nil {
		return err
	}
	if err := hostruleService.LoadIdentityCA(global.GVA_CONFIG.Agent.IdentityCA, global.GVA_CONFIG.Agent.IdentityKey); err != nil {
		return err
	}
	global.GVA_LOG.Info("init data success")
	return nil
}
