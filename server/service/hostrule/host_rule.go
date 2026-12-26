package hostrule

import (
	"errors"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"

	"gorm.io/gorm"
)

type HostRuleService struct{}

// checkRuleOnHost rejects a rule that would exceed the host limit or duplicate another rule's match.
func checkRuleOnHost(rule hostrule.HostRule) error {
	var rules []hostrule.HostRule
	if err := global.GVA_DB.Where("host_id = ? AND id <> ?", rule.HostID, rule.ID).Find(&rules).Error; err != nil {
		return err
	}
	if rule.ID == 0 && len(rules) >= maxRulesPerHost {
		return ErrHostOwnRuleLimit
	}
	for _, other := range rules {
		if other.SameMatch(rule) {
			return ErrDuplicateHostRule
		}
	}
	return nil
}

func (s *HostRuleService) CreateHostRule(rule *hostrule.HostRule) (err error) {
	if err = rule.Normalize(); err != nil {
		return err
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	rule.ID = 0
	if _, err = (&HostService{}).GetHost(rule.HostID); err != nil {
		return err
	}
	if err = checkRuleOnHost(*rule); err != nil {
		return err
	}
	return changePolicy(func(tx *gorm.DB) error {
		if err := tx.Create(rule).Error; err != nil {
			return err
		}
		return checkHostRuleLimits(tx, []uint{rule.HostID})
	})
}

func (s *HostRuleService) UpdateHostRule(rule hostrule.HostRule) (err error) {
	if err = rule.Normalize(); err != nil {
		return err
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	current, err := s.GetHostRule(rule.ID)
	if err != nil {
		return err
	}
	if current.HostID != rule.HostID {
		return ErrRuleHostChange
	}
	if current.SameMatch(rule) && current.Description == rule.Description {
		return nil
	}
	if err = checkRuleOnHost(rule); err != nil {
		return err
	}
	return changePolicy(func(tx *gorm.DB) error {
		return tx.Model(&current).Select("direction", "action", "priority", "protocol", "port_from", "port_to", "cidr", "description").Updates(&rule).Error
	})
}

func (s *HostRuleService) DeleteHostRule(id uint) (err error) {
	writeMu.Lock()
	defer writeMu.Unlock()
	rule, err := s.GetHostRule(id)
	if err != nil {
		return err
	}
	return changePolicy(func(tx *gorm.DB) error { return tx.Delete(&rule).Error })
}

func (s *HostRuleService) GetHostRule(id uint) (rule hostrule.HostRule, err error) {
	err = global.GVA_DB.First(&rule, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrHostRule
	}
	return rule, err
}

// GetHostRuleInfoList lists a host's own rules in the order agents match them.
func (s *HostRuleService) GetHostRuleInfoList(info hostruleReq.HostRuleSearch) (list []hostrule.HostRule, total int64, err error) {
	if _, err = (&HostService{}).GetHost(info.HostID); err != nil {
		return nil, 0, err
	}
	db := global.GVA_DB.Model(&hostrule.HostRule{}).Where("host_id = ?", info.HostID)
	if err = db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err = db.Scopes(info.Paginate(), evaluationOrder).Find(&list).Error
	return list, total, err
}
