package initialize_test

import (
	"testing"

	"hostrules/server/global"
	"hostrules/server/initialize"
	"hostrules/server/internal/testdb"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"
	"hostrules/server/service"

	wire "hostrules/pkg/hostrule"
)

// Row types of the previous release, copied so the test builds the exact old schema.
type oldMeta struct {
	Name  string `gorm:"primaryKey;size:32"`
	Value uint64
}
type oldGroup struct {
	ID   uint64 `gorm:"primaryKey;autoIncrement:false"`
	Name string `gorm:"size:80;not null"`
}
type oldHost struct {
	ID          string `gorm:"primaryKey;size:64"`
	GroupID     uint64 `gorm:"not null"`
	Platform    string `gorm:"size:16;not null"`
	TokenDigest string `gorm:"size:64;not null"`
}
type oldSecurityGroup struct {
	ID          uint64 `gorm:"primaryKey;autoIncrement:false"`
	Name        string `gorm:"size:64;not null"`
	Description string `gorm:"size:1024;not null"`
	Default     bool   `gorm:"column:is_default;not null"`
}
type oldSecurityRule struct {
	ID              uint64 `gorm:"primaryKey;autoIncrement:false"`
	SecurityGroupID uint64 `gorm:"not null;index"`
	Direction       string `gorm:"size:8;not null"`
	Action          string `gorm:"size:8;not null"`
	Priority        uint8  `gorm:"not null"`
	Protocol        string `gorm:"size:8;not null"`
	PortFrom        uint16 `gorm:"not null"`
	PortTo          uint16 `gorm:"not null"`
	CIDR            string `gorm:"column:cidr;size:43;not null"`
	Description     string `gorm:"size:1024;not null"`
}
type oldBinding struct {
	HostID          string `gorm:"primaryKey;size:64"`
	SecurityGroupID uint64 `gorm:"primaryKey;autoIncrement:false"`
}
type oldProtection struct {
	AgentID string `gorm:"primaryKey;size:64"`
	wire.Protection
}
type oldSSHKey struct {
	Address     string `gorm:"primaryKey;size:260"`
	Fingerprint string `gorm:"size:64;not null"`
}

func (oldMeta) TableName() string          { return "hr_meta" }
func (oldGroup) TableName() string         { return "hr_groups" }
func (oldHost) TableName() string          { return "hr_hosts" }
func (oldSecurityGroup) TableName() string { return "hr_security_groups" }
func (oldSecurityRule) TableName() string  { return "hr_security_rules" }
func (oldBinding) TableName() string       { return "hr_host_security_groups" }
func (oldProtection) TableName() string    { return "hr_protections" }
func (oldSSHKey) TableName() string        { return "hr_ssh_host_keys" }

func TestMigrateLegacyTables(t *testing.T) {
	testdb.OpenRaw(t)
	db := global.GVA_DB
	if err := db.AutoMigrate(&oldMeta{}, &oldGroup{}, &oldHost{}, &oldSecurityGroup{}, &oldSecurityRule{}, &oldBinding{}, &oldProtection{}, &oldSSHKey{}); err != nil {
		t.Fatal(err)
	}
	digest := "aa5ddc2f1a2f9d8a4e5bd9d4e1bd5b9f02a5d0f4a8c8e8f2a3c9d1e0b7a6f5e4"
	protection := wire.DefaultProtection()
	protection.Enabled = true
	rows := []any{
		&[]oldMeta{{"revision", 25}, {"next_group_id", 2}, {"next_security_group_id", 4}, {"next_security_rule_id", 14}},
		&oldGroup{1, "linux"},
		&[]oldHost{{"linux-lab-0-15", 1, "linux", digest}, {"linux-60a9", 1, "linux", digest}, {"env-only", 0, "", ""}},
		&[]oldSecurityGroup{{1, "默认安全组", "新主机自动加入", true}, {3, "实验-全放行", "", false}},
		&[]oldSecurityRule{
			{1, 1, "ingress", "allow", 100, "tcp", 22, 22, "0.0.0.0/0", "SSH"},
			{9, 3, "ingress", "allow", 100, "all", 0, 0, "0.0.0.0/0", ""},
			{13, 3, "egress", "deny", 1, "tcp", 18880, 18880, "192.168.1.12/32", "实验"},
		},
		&[]oldBinding{{"linux-60a9", 1}, {"linux-lab-0-15", 1}, {"linux-lab-0-15", 3}, {"env-only", 3}},
		&oldProtection{"linux-lab-0-15", protection},
		&oldSSHKey{"192.168.1.22:22", "SHA256:" + "k"},
	}
	for _, row := range rows {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}

	if err := initialize.RegisterTables(); err != nil {
		t.Fatal(err)
	}
	if err := initialize.InitData(); err != nil {
		t.Fatal(err)
	}
	if db.Migrator().HasTable("hr_meta") || db.Migrator().HasTable("hr_groups") || db.Migrator().HasTable("hr_protections") {
		t.Fatal("legacy tables remain")
	}
	services := service.ServiceGroupApp.HostruleServiceGroup
	var revision hostrule.PolicyRevision
	db.First(&revision, 1)
	if revision.Revision != 25 {
		t.Fatalf("revision: %d", revision.Revision)
	}
	groups, total, err := services.GetSecurityGroupInfoList(hostruleReq.SecurityGroupSearch{})
	if err != nil || total != 2 || groups[0].ID != 1 || !groups[0].IsDefault || groups[0].Description != "放行 SSH、远程桌面和 Ping，可按需加入主机" || groups[1].ID != 3 || groups[1].Hosts != 1 || groups[1].EgressRules != 1 {
		t.Fatalf("security groups: %+v %v", groups, err)
	}
	hosts, total, err := services.GetHostInfoList(hostruleReq.HostSearch{})
	if err != nil || total != 2 {
		t.Fatalf("hosts: %+v %v", hosts, err)
	}
	lab := hosts[1]
	if lab.AgentID != "linux-lab-0-15" || lab.ProjectGroupID != 1 || len(lab.SecurityGroupIDs) != 2 || lab.TokenDigest != digest {
		t.Fatalf("migrated host: %+v", lab)
	}
	settings, err := services.FindProtection(lab.ID)
	if err != nil || !settings.Config.Enabled {
		t.Fatalf("protection: %+v %v", settings, err)
	}
	effective, err := services.GetEffectiveRules(lab.ID)
	if err != nil || len(effective.Rules) != 3 || effective.Rules[0].ID != 13 || effective.Rules[0].CIDR != "192.168.1.12/32" {
		t.Fatalf("effective rules: %+v %v", effective, err)
	}
	// New rows continue after the migrated IDs.
	sg := hostrule.SecurityGroup{Name: "new"}
	if err := services.CreateSecurityGroup(&sg); err != nil || sg.ID != 4 {
		t.Fatalf("new group ID: %d %v", sg.ID, err)
	}
	var keys int64
	db.Model(&hostrule.SSHHostKey{}).Count(&keys)
	if keys != 1 {
		t.Fatalf("ssh keys: %d", keys)
	}
	// A second start finds no legacy tables and changes nothing.
	if err := initialize.RegisterTables(); err != nil {
		t.Fatal(err)
	}
	if err := initialize.InitData(); err != nil {
		t.Fatal(err)
	}
	if _, total, _ := services.GetSecurityGroupInfoList(hostruleReq.SecurityGroupSearch{}); total != 3 {
		t.Fatalf("restart changed security groups: %d", total)
	}
}
