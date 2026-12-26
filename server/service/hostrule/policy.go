package hostrule

import (
	"errors"
	"sync"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"

	"gorm.io/gorm"
	wire "hostrules/pkg/hostrule"
)

// writeMu serializes changes so limit and duplicate checks see the state they write against.
var writeMu sync.Mutex

var changes = struct {
	sync.Mutex
	ch chan struct{}
}{ch: make(chan struct{})}

// policyChanges is closed after the next committed policy change.
func policyChanges() <-chan struct{} {
	changes.Lock()
	defer changes.Unlock()
	return changes.ch
}

func notifyPolicyChanged() {
	changes.Lock()
	close(changes.ch)
	changes.ch = make(chan struct{})
	changes.Unlock()
}

// changePolicy runs fn in a transaction, increments the policy revision and wakes connected agents.
func changePolicy(fn func(tx *gorm.DB) error) error {
	err := global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := fn(tx); err != nil {
			return err
		}
		return tx.Model(&hostrule.PolicyRevision{}).Where("id = ?", 1).
			UpdateColumn("revision", gorm.Expr("revision + 1")).Error
	})
	if err == nil {
		notifyPolicyChanged()
	}
	return err
}

func currentRevision(db *gorm.DB) (uint64, error) {
	var row hostrule.PolicyRevision
	err := db.First(&row, 1).Error
	return row.Revision, err
}

// evaluationOrder sorts rules the way agents match them: priority 1 first, deny before allow, then by ID.
func evaluationOrder(db *gorm.DB) *gorm.DB {
	return db.Order("priority").Order("CASE WHEN action = 'deny' THEN 0 ELSE 1 END").Order("id")
}

func hostGroupIDs(db *gorm.DB, hostID uint) (ids []uint, err error) {
	err = db.Model(&hostrule.HostSecurityGroup{}).Where("host_id = ?", hostID).Order("security_group_id").Pluck("security_group_id", &ids).Error
	return ids, err
}

func rulesForGroups(db *gorm.DB, groupIDs []uint) (rules []hostrule.SecurityRule, err error) {
	if len(groupIDs) == 0 {
		return []hostrule.SecurityRule{}, nil
	}
	err = db.Scopes(evaluationOrder).Where("security_group_id IN ?", groupIDs).Find(&rules).Error
	return rules, err
}

func rulesForHost(db *gorm.DB, hostID uint) (rules []hostrule.HostRule, err error) {
	err = db.Scopes(evaluationOrder).Where("host_id = ?", hostID).Find(&rules).Error
	return rules, err
}

// buildPolicy assembles the snapshot sent to one host. Agents match rules in the order sent,
// so the host's own rules precede its security group rules. Filtering is off while the host
// has neither its own rules nor a security group.
func buildPolicy(db *gorm.DB, host hostrule.Host) (policy wire.Policy, err error) {
	if policy.Revision, err = currentRevision(db); err != nil {
		return policy, err
	}
	own, err := rulesForHost(db, host.ID)
	if err != nil {
		return policy, err
	}
	groups, err := hostGroupIDs(db, host.ID)
	if err != nil {
		return policy, err
	}
	rules, err := rulesForGroups(db, groups)
	if err != nil {
		return policy, err
	}
	policy.Filtering = len(own) > 0 || len(groups) > 0
	policy.Rules = make([]wire.SecurityRule, 0, len(own)+len(rules))
	for _, rule := range own {
		policy.Rules = append(policy.Rules, rule.Wire())
	}
	for _, rule := range rules {
		policy.Rules = append(policy.Rules, rule.Wire())
	}
	var protection hostrule.HostProtection
	err = db.Where("host_id = ?", host.ID).First(&protection).Error
	switch {
	case err == nil:
		if protection.Enabled {
			policy.Protection = protection.Protection
		}
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return policy, err
	}
	return policy, nil
}

type ruleCount struct {
	HostID    uint
	Direction string
	Total     int
}

// groupHosts selects the hosts that belong to a security group, for use as a subquery.
func groupHosts(tx *gorm.DB, groupID uint) *gorm.DB {
	return tx.Model(&hostrule.HostSecurityGroup{}).Select("host_id").Where("security_group_id = ?", groupID)
}

// checkHostRuleLimits fails when any of the hosts would enforce too many merged rules in one direction.
// hosts is a list of host IDs or a subquery selecting them.
func checkHostRuleLimits(tx *gorm.DB, hosts any) error {
	var groupCounts, ownCounts []ruleCount
	err := tx.Model(&hostrule.SecurityRule{}).
		Select("hs.host_id AS host_id, hr_security_rules.direction AS direction, COUNT(*) AS total").
		Joins("JOIN hr_host_security_groups hs ON hs.security_group_id = hr_security_rules.security_group_id").
		Where("hs.host_id IN (?)", hosts).
		Group("hs.host_id, hr_security_rules.direction").
		Scan(&groupCounts).Error
	if err != nil {
		return err
	}
	err = tx.Model(&hostrule.HostRule{}).
		Select("host_id, direction, COUNT(*) AS total").
		Where("host_id IN (?)", hosts).
		Group("host_id, direction").
		Scan(&ownCounts).Error
	if err != nil {
		return err
	}
	type key struct {
		host      uint
		direction string
	}
	totals := make(map[key]int, len(groupCounts)+len(ownCounts))
	for _, count := range append(groupCounts, ownCounts...) {
		k := key{count.HostID, count.Direction}
		totals[k] += count.Total
		if totals[k] > wire.MaxRulesPerDirection {
			return ErrHostRuleLimit
		}
	}
	return nil
}
