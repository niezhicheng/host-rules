package hostrule

import (
	"errors"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"
	hostruleRes "hostrules/server/model/hostrule/response"

	"gorm.io/gorm"
)

type SecurityRuleService struct{}

// checkRuleInGroup rejects a rule that would exceed the group limit or duplicate another rule's match.
func checkRuleInGroup(rule hostrule.SecurityRule) error {
	var rules []hostrule.SecurityRule
	if err := global.GVA_DB.Where("security_group_id = ? AND id <> ?", rule.SecurityGroupID, rule.ID).Find(&rules).Error; err != nil {
		return err
	}
	if rule.ID == 0 && len(rules) >= maxRulesPerGroup {
		return ErrGroupRuleLimit
	}
	for _, other := range rules {
		if other.SameMatch(rule) {
			return ErrDuplicateRule
		}
	}
	return nil
}

func (s *SecurityRuleService) CreateSecurityRule(rule *hostrule.SecurityRule) (err error) {
	if err = rule.Normalize(); err != nil {
		return err
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	rule.ID = 0
	if _, err = (&SecurityGroupService{}).GetSecurityGroup(rule.SecurityGroupID); err != nil {
		return err
	}
	if err = checkRuleInGroup(*rule); err != nil {
		return err
	}
	return changePolicy(func(tx *gorm.DB) error {
		if err := tx.Create(rule).Error; err != nil {
			return err
		}
		return checkHostRuleLimits(tx, groupHosts(tx, rule.SecurityGroupID))
	})
}

func (s *SecurityRuleService) UpdateSecurityRule(rule hostrule.SecurityRule) (err error) {
	if err = rule.Normalize(); err != nil {
		return err
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	current, err := s.GetSecurityRule(rule.ID)
	if err != nil {
		return err
	}
	if current.SecurityGroupID != rule.SecurityGroupID {
		return ErrRuleGroupChange
	}
	if current.SameMatch(rule) && current.Description == rule.Description {
		return nil
	}
	if err = checkRuleInGroup(rule); err != nil {
		return err
	}
	return changePolicy(func(tx *gorm.DB) error {
		err := tx.Model(&current).Select("direction", "action", "priority", "protocol", "port_from", "port_to", "cidr", "description").Updates(&rule).Error
		if err != nil {
			return err
		}
		return checkHostRuleLimits(tx, groupHosts(tx, rule.SecurityGroupID))
	})
}

func (s *SecurityRuleService) DeleteSecurityRule(id uint) (err error) {
	writeMu.Lock()
	defer writeMu.Unlock()
	rule, err := s.GetSecurityRule(id)
	if err != nil {
		return err
	}
	return changePolicy(func(tx *gorm.DB) error { return tx.Delete(&rule).Error })
}

func (s *SecurityRuleService) GetSecurityRule(id uint) (rule hostrule.SecurityRule, err error) {
	err = global.GVA_DB.First(&rule, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrSecurityRule
	}
	return rule, err
}

// GetSecurityRuleInfoList lists a group's rules in the order agents match them.
func (s *SecurityRuleService) GetSecurityRuleInfoList(info hostruleReq.SecurityRuleSearch) (list []hostrule.SecurityRule, total int64, err error) {
	if _, err = (&SecurityGroupService{}).GetSecurityGroup(info.SecurityGroupID); err != nil {
		return nil, 0, err
	}
	db := global.GVA_DB.Model(&hostrule.SecurityRule{}).Where("security_group_id = ?", info.SecurityGroupID)
	if err = db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err = db.Scopes(info.Paginate(), evaluationOrder).Find(&list).Error
	return list, total, err
}

// GetEffectiveRules returns the merged rules a host enforces, in evaluation order:
// the host's own rules first, then its security group rules.
func (s *SecurityRuleService) GetEffectiveRules(hostID uint) (res hostruleRes.EffectiveRules, err error) {
	if _, err = (&HostService{}).GetHost(hostID); err != nil {
		return res, err
	}
	if res.Revision, err = currentRevision(global.GVA_DB); err != nil {
		return res, err
	}
	own, err := rulesForHost(global.GVA_DB, hostID)
	if err != nil {
		return res, err
	}
	groupIDs, err := hostGroupIDs(global.GVA_DB, hostID)
	if err != nil {
		return res, err
	}
	rules, err := rulesForGroups(global.GVA_DB, groupIDs)
	if err != nil {
		return res, err
	}
	var groups []hostrule.SecurityGroup
	if len(groupIDs) > 0 {
		if err = global.GVA_DB.Where("id IN ?", groupIDs).Find(&groups).Error; err != nil {
			return res, err
		}
	}
	names := make(map[uint]string, len(groups))
	for _, group := range groups {
		names[group.ID] = group.Name
	}
	res.Filtering = len(own) > 0 || len(groupIDs) > 0
	res.Rules = make([]hostruleRes.EffectiveRule, 0, len(own)+len(rules))
	for _, rule := range own {
		res.Rules = append(res.Rules, hostruleRes.EffectiveRule{SecurityRule: rule.SecurityRule(), Source: hostruleRes.RuleSourceHost})
	}
	for _, rule := range rules {
		res.Rules = append(res.Rules, hostruleRes.EffectiveRule{
			SecurityRule: rule, Source: hostruleRes.RuleSourceGroup, SecurityGroupName: names[rule.SecurityGroupID],
		})
	}
	return res, nil
}
