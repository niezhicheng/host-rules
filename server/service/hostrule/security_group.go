package hostrule

import (
	"errors"
	"fmt"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"
	hostruleRes "hostrules/server/model/hostrule/response"

	"gorm.io/gorm"
	wire "hostrules/pkg/hostrule"
)

type SecurityGroupService struct{}

func securityGroupNameTaken(name string, id uint) (bool, error) {
	var count int64
	err := global.GVA_DB.Model(&hostrule.SecurityGroup{}).Where("LOWER(name) = LOWER(?) AND id <> ?", name, id).Count(&count).Error
	return count > 0, err
}

func (s *SecurityGroupService) CreateSecurityGroup(sg *hostrule.SecurityGroup) (err error) {
	if err = sg.Normalize(); err != nil {
		return err
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	sg.ID, sg.IsDefault = 0, false
	if taken, err := securityGroupNameTaken(sg.Name, 0); err != nil || taken {
		if taken {
			return ErrSecurityGroupDuplicate
		}
		return err
	}
	var total int64
	if err = global.GVA_DB.Model(&hostrule.SecurityGroup{}).Count(&total).Error; err != nil {
		return err
	}
	if total >= maxSecurityGroups {
		return ErrSecurityGroupLimit
	}
	return global.GVA_DB.Create(sg).Error
}

func (s *SecurityGroupService) UpdateSecurityGroup(sg hostrule.SecurityGroup) (err error) {
	if err = sg.Normalize(); err != nil {
		return err
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	if _, err = s.GetSecurityGroup(sg.ID); err != nil {
		return err
	}
	if taken, err := securityGroupNameTaken(sg.Name, sg.ID); err != nil || taken {
		if taken {
			return ErrSecurityGroupDuplicate
		}
		return err
	}
	return global.GVA_DB.Model(&hostrule.SecurityGroup{}).Where("id = ?", sg.ID).
		Updates(map[string]any{"name": sg.Name, "description": sg.Description}).Error
}

// DeleteSecurityGroup deletes an unused group and its rules. The default group cannot be deleted.
func (s *SecurityGroupService) DeleteSecurityGroup(id uint) (err error) {
	writeMu.Lock()
	defer writeMu.Unlock()
	sg, err := s.GetSecurityGroup(id)
	if err != nil {
		return err
	}
	if sg.IsDefault {
		return ErrDefaultSecurityGroup
	}
	var hosts int64
	if err = global.GVA_DB.Model(&hostrule.HostSecurityGroup{}).Where("security_group_id = ?", id).Count(&hosts).Error; err != nil {
		return err
	}
	if hosts > 0 {
		return ErrSecurityGroupInUse
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("security_group_id = ?", id).Delete(&hostrule.SecurityRule{}).Error; err != nil {
			return err
		}
		return tx.Delete(&sg).Error
	})
}

func (s *SecurityGroupService) GetSecurityGroup(id uint) (sg hostrule.SecurityGroup, err error) {
	err = global.GVA_DB.First(&sg, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrSecurityGroup
	}
	return sg, err
}

type groupCount struct {
	SecurityGroupID uint
	Direction       string
	Total           int64
}

func (s *SecurityGroupService) GetSecurityGroupInfoList(info hostruleReq.SecurityGroupSearch) (list []hostruleRes.SecurityGroupResponse, total int64, err error) {
	db := global.GVA_DB.Model(&hostrule.SecurityGroup{})
	if info.Keyword != "" {
		db = db.Where("name LIKE ?", "%"+info.Keyword+"%")
	}
	if err = db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var groups []hostrule.SecurityGroup
	if err = db.Scopes(info.Paginate()).Order("is_default DESC").Order("id").Find(&groups).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uint, 0, len(groups))
	for _, group := range groups {
		ids = append(ids, group.ID)
	}
	var rules, hosts []groupCount
	if len(ids) > 0 {
		if err = global.GVA_DB.Model(&hostrule.SecurityRule{}).Select("security_group_id, direction, COUNT(*) AS total").
			Where("security_group_id IN ?", ids).Group("security_group_id, direction").Scan(&rules).Error; err != nil {
			return nil, 0, err
		}
		if err = global.GVA_DB.Model(&hostrule.HostSecurityGroup{}).Select("security_group_id, COUNT(*) AS total").
			Where("security_group_id IN ?", ids).Group("security_group_id").Scan(&hosts).Error; err != nil {
			return nil, 0, err
		}
	}
	index := make(map[uint]int, len(groups))
	list = make([]hostruleRes.SecurityGroupResponse, 0, len(groups))
	for _, group := range groups {
		index[group.ID] = len(list)
		list = append(list, hostruleRes.SecurityGroupResponse{SecurityGroup: group})
	}
	for _, row := range rules {
		if row.Direction == wire.Ingress {
			list[index[row.SecurityGroupID]].IngressRules = row.Total
		} else {
			list[index[row.SecurityGroupID]].EgressRules = row.Total
		}
	}
	for _, row := range hosts {
		list[index[row.SecurityGroupID]].Hosts = row.Total
	}
	return list, total, nil
}

const defaultSecurityGroupDescription = "放行 SSH、远程桌面和 Ping，可按需加入主机"

// Descriptions written by earlier versions, when new hosts joined the default group automatically.
var legacyDefaultDescriptions = []string{
	"新主机自动加入",
	"新主机自动加入，放行 SSH、远程桌面和 Ping",
}

// EnsureDefaultSecurityGroup creates the optional default group: SSH, RDP and ping from anywhere.
// Existing hosts are not added to it. A leftover factory description is refreshed; a user-edited one is kept.
func (s *SecurityGroupService) EnsureDefaultSecurityGroup() error {
	var group hostrule.SecurityGroup
	err := global.GVA_DB.Where("is_default = ?", true).First(&group).Error
	if err == nil {
		for _, legacy := range legacyDefaultDescriptions {
			if group.Description == legacy {
				return global.GVA_DB.Model(&group).Update("description", defaultSecurityGroupDescription).Error
			}
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	name := "默认安全组"
	for i := 2; ; i++ {
		taken, err := securityGroupNameTaken(name, 0)
		if err != nil {
			return err
		}
		if !taken {
			break
		}
		name = fmt.Sprintf("默认安全组 %d", i)
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		group := hostrule.SecurityGroup{Name: name, Description: defaultSecurityGroupDescription, IsDefault: true}
		if err := tx.Create(&group).Error; err != nil {
			return err
		}
		for _, input := range wire.DefaultSecurityRules() {
			rule := hostrule.SecurityRule{SecurityGroupID: group.ID, Direction: input.Direction, Action: input.Action, Priority: input.Priority,
				Protocol: input.Protocol, PortFrom: input.PortFrom, PortTo: input.PortTo, CIDR: input.CIDR, Description: input.Description}
			if err := tx.Create(&rule).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
