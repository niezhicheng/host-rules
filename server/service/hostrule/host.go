package hostrule

import (
	"errors"
	"slices"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"
	hostruleRes "hostrules/server/model/hostrule/response"

	"gorm.io/gorm"
	wire "hostrules/pkg/hostrule"
)

type HostService struct{}

func preloadGroupIDs(db *gorm.DB) *gorm.DB {
	return db.Select("id").Order("id")
}

func (s *HostService) GetHost(id uint) (host hostrule.Host, err error) {
	err = global.GVA_DB.Preload("SecurityGroups", preloadGroupIDs).First(&host, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrHost
	}
	return host, err
}

func (s *HostService) FindHost(id uint) (res hostruleRes.HostResponse, err error) {
	host, err := s.GetHost(id)
	if err != nil {
		return res, err
	}
	return hostResponse(host), nil
}

func (s *HostService) GetHostInfoList(info hostruleReq.HostSearch) (list []hostruleRes.HostResponse, total int64, err error) {
	db := global.GVA_DB.Model(&hostrule.Host{})
	if info.Keyword != "" {
		db = db.Where("agent_id LIKE ?", "%"+info.Keyword+"%")
	}
	if info.ProjectGroupID != nil {
		db = db.Where("project_group_id = ?", *info.ProjectGroupID)
	}
	if info.SecurityGroupID != nil {
		db = db.Where("id IN (?)", groupHosts(global.GVA_DB, *info.SecurityGroupID))
	}
	if err = db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var hosts []hostrule.Host
	if err = db.Scopes(info.Paginate()).Preload("SecurityGroups", preloadGroupIDs).Order("agent_id").Find(&hosts).Error; err != nil {
		return nil, 0, err
	}
	list = make([]hostruleRes.HostResponse, 0, len(hosts))
	for _, host := range hosts {
		list = append(list, hostResponse(host))
	}
	return list, total, nil
}

// RegisterHost creates a host. New hosts start with no security group and receive a certificate at install time.
func (s *HostService) RegisterHost(r hostruleReq.RegisterHost) (res hostruleRes.Enrollment, err error) {
	if !wire.ValidAgentID(r.AgentID) {
		return res, ErrHostID
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	var count int64
	if err = global.GVA_DB.Model(&hostrule.Host{}).Where("agent_id = ?", r.AgentID).Count(&count).Error; err != nil {
		return res, err
	}
	if count > 0 {
		return res, ErrHostDuplicate
	}
	if err = projectGroupExists(r.ProjectGroupID); err != nil {
		return res, err
	}
	if err = global.GVA_DB.Model(&hostrule.Host{}).Count(&count).Error; err != nil {
		return res, err
	}
	if count >= maxHosts {
		return res, ErrHostLimit
	}
	host := hostrule.Host{AgentID: r.AgentID, ProjectGroupID: r.ProjectGroupID, Platform: r.Platform}
	if err = global.GVA_DB.Create(&host).Error; err != nil {
		return res, err
	}
	return hostruleRes.Enrollment{Host: host}, nil
}

func (s *HostService) MoveHost(r hostruleReq.MoveHost) (err error) {
	writeMu.Lock()
	defer writeMu.Unlock()
	host, err := s.GetHost(r.ID)
	if err != nil {
		return err
	}
	if err = projectGroupExists(r.ProjectGroupID); err != nil {
		return err
	}
	if host.ProjectGroupID == r.ProjectGroupID {
		return nil
	}
	return global.GVA_DB.Model(&hostrule.Host{}).Where("id = ?", host.ID).Update("project_group_id", r.ProjectGroupID).Error
}

// SetHostSecurityGroups replaces the groups a host belongs to. An empty list stops filtering on the host.
func (s *HostService) SetHostSecurityGroups(r hostruleReq.SetHostSecurityGroups) (err error) {
	ids := slices.Compact(slices.Sorted(slices.Values(r.SecurityGroupIDs)))
	if len(ids) > maxGroupsPerHost {
		return ErrHostGroupLimit
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	host, err := s.GetHost(r.ID)
	if err != nil {
		return err
	}
	var groups []hostrule.SecurityGroup
	if len(ids) > 0 {
		if err = global.GVA_DB.Where("id IN ?", ids).Order("id").Find(&groups).Error; err != nil {
			return err
		}
		if len(groups) != len(ids) {
			return ErrSecurityGroup
		}
	}
	current := make([]uint, 0, len(host.SecurityGroups))
	for _, group := range host.SecurityGroups {
		current = append(current, group.ID)
	}
	if slices.Equal(current, ids) {
		return nil
	}
	return changePolicy(func(tx *gorm.DB) error {
		if err := tx.Model(&host).Omit("SecurityGroups.*").Association("SecurityGroups").Replace(groups); err != nil {
			return err
		}
		return checkHostRuleLimits(tx, []uint{host.ID})
	})
}

// DiscardEnrollment removes a registration whose agent never connected and has no host settings.
func (s *HostService) DiscardEnrollment(agentID string) error {
	writeMu.Lock()
	defer writeMu.Unlock()
	host, ok := lookupHost(agentID)
	if !ok {
		return ErrHost
	}
	if _, seen := reportFor(agentID); seen {
		return nil
	}
	var protections int64
	if err := global.GVA_DB.Model(&hostrule.HostProtection{}).Where("host_id = ?", host.ID).Count(&protections).Error; err != nil || protections > 0 {
		return err
	}
	return global.GVA_DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("host_id = ?", host.ID).Delete(&hostrule.HostSecurityGroup{}).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("host_id = ?", host.ID).Delete(&hostrule.HostRule{}).Error; err != nil {
			return err
		}
		return tx.Unscoped().Delete(&host).Error
	})
}

func (s *HostService) HostPlatform(agentID string) string {
	var host hostrule.Host
	if err := global.GVA_DB.Select("platform").Where("agent_id = ?", agentID).First(&host).Error; err != nil {
		return ""
	}
	return host.Platform
}

// allHosts returns every host with its last report, for the topology view.
func allHosts() ([]hostruleRes.HostResponse, error) {
	var hosts []hostrule.Host
	if err := global.GVA_DB.Order("agent_id").Find(&hosts).Error; err != nil {
		return nil, err
	}
	list := make([]hostruleRes.HostResponse, 0, len(hosts))
	for _, host := range hosts {
		list = append(list, hostResponse(host))
	}
	return list, nil
}
