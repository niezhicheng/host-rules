package initialize

import (
	"fmt"
	"sort"

	"hostrules/server/model/hostrule"

	"gorm.io/gorm"
	wire "hostrules/pkg/hostrule"
)

// Tables written by versions before the gin-vue-admin layout. hr_meta only exists in those versions.
var legacyTables = []string{
	"hr_meta", "hr_groups", "hr_hosts", "hr_security_groups", "hr_security_rules",
	"hr_host_security_groups", "hr_protections", "hr_ssh_host_keys", "hr_rules",
}

type legacyData struct {
	revision uint64
	groups   []struct {
		ID   uint
		Name string
	}
	hosts []struct {
		ID, Platform, TokenDigest string
		GroupID                   uint
	}
	sgs []struct {
		ID                uint
		Name, Description string
		IsDefault         bool
	}
	rules    []legacyRule
	bindings []struct {
		HostID          string
		SecurityGroupID uint
	}
	protection []struct {
		AgentID string
		wire.Protection
	}
	keys []struct{ Address, Fingerprint string }
}

type legacyRule struct {
	ID              uint
	SecurityGroupID uint
	Direction       string
	Action          string
	Priority        uint8
	Protocol        string
	PortFrom        uint16
	PortTo          uint16
	CIDR            string `gorm:"column:cidr"`
	Description     string
}

func loadLegacyData(db *gorm.DB) (*legacyData, error) {
	if !db.Migrator().HasTable("hr_meta") {
		return nil, nil
	}
	var data legacyData
	var meta []struct {
		Name  string
		Value uint64
	}
	reads := []struct {
		table string
		dest  any
	}{
		{"hr_meta", &meta}, {"hr_groups", &data.groups}, {"hr_hosts", &data.hosts},
		{"hr_security_groups", &data.sgs}, {"hr_security_rules", &data.rules},
		{"hr_host_security_groups", &data.bindings}, {"hr_protections", &data.protection},
		{"hr_ssh_host_keys", &data.keys},
	}
	for _, read := range reads {
		if !db.Migrator().HasTable(read.table) {
			continue
		}
		if err := db.Table(read.table).Find(read.dest).Error; err != nil {
			return nil, fmt.Errorf("读取旧表 %s: %w", read.table, err)
		}
	}
	for _, row := range meta {
		if row.Name == "revision" {
			data.revision = row.Value
		}
	}
	return &data, nil
}

// migrateLegacy replaces the old tables with the current schema and copies their rows,
// keeping project group, security group and rule IDs. Hosts get numeric IDs.
func migrateLegacy(tx *gorm.DB, data *legacyData, migrate func(*gorm.DB) error) error {
	for _, table := range legacyTables {
		if err := tx.Migrator().DropTable(table); err != nil {
			return err
		}
	}
	if err := migrate(tx); err != nil {
		return err
	}
	for _, g := range data.groups {
		group := hostrule.ProjectGroup{Name: g.Name}
		group.ID = g.ID
		if err := tx.Create(&group).Error; err != nil {
			return err
		}
	}
	for _, g := range data.sgs {
		sg := hostrule.SecurityGroup{Name: g.Name, Description: g.Description, IsDefault: g.IsDefault}
		sg.ID = g.ID
		if err := tx.Create(&sg).Error; err != nil {
			return err
		}
	}
	for _, r := range data.rules {
		rule := hostrule.SecurityRule{SecurityGroupID: r.SecurityGroupID, Direction: r.Direction, Action: r.Action, Priority: r.Priority,
			Protocol: r.Protocol, PortFrom: r.PortFrom, PortTo: r.PortTo, CIDR: r.CIDR, Description: r.Description}
		rule.ID = r.ID
		if err := tx.Create(&rule).Error; err != nil {
			return err
		}
	}
	sort.Slice(data.hosts, func(i, j int) bool { return data.hosts[i].ID < data.hosts[j].ID })
	hostIDs := make(map[string]uint, len(data.hosts))
	for _, h := range data.hosts {
		if h.TokenDigest == "" {
			continue // Hosts configured only through the removed HOSTRULE_AGENT_TOKENS variable.
		}
		host := hostrule.Host{AgentID: h.ID, ProjectGroupID: h.GroupID, Platform: h.Platform, TokenDigest: h.TokenDigest}
		if err := tx.Create(&host).Error; err != nil {
			return err
		}
		hostIDs[h.ID] = host.ID
	}
	for _, b := range data.bindings {
		if id, ok := hostIDs[b.HostID]; ok {
			if err := tx.Create(&hostrule.HostSecurityGroup{HostID: id, SecurityGroupID: b.SecurityGroupID}).Error; err != nil {
				return err
			}
		}
	}
	for _, p := range data.protection {
		if id, ok := hostIDs[p.AgentID]; ok {
			if err := tx.Create(&hostrule.HostProtection{HostID: id, Protection: p.Protection}).Error; err != nil {
				return err
			}
		}
	}
	for _, k := range data.keys {
		if err := tx.Create(&hostrule.SSHHostKey{Address: k.Address, Fingerprint: k.Fingerprint}).Error; err != nil {
			return err
		}
	}
	if err := tx.Create(&hostrule.PolicyRevision{ID: 1, Revision: data.revision}).Error; err != nil {
		return err
	}
	if tx.Dialector.Name() == "postgres" {
		// Rows inserted with explicit IDs do not advance PostgreSQL sequences.
		for _, table := range []string{"hr_project_groups", "hr_security_groups", "hr_security_rules"} {
			if err := tx.Exec(fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%s', 'id'), COALESCE(MAX(id), 0) + 1, false) FROM %s", table, table)).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
