package hostrule

import (
	"errors"
	"strings"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"

	"gorm.io/gorm"
)

type ProjectGroupService struct{}

func normalizeProjectGroup(group *hostrule.ProjectGroup) error {
	group.Name = strings.TrimSpace(group.Name)
	if n := len([]rune(group.Name)); n < 1 || n > 80 {
		return ErrProjectGroupName
	}
	if group.Name == "默认分组" {
		return ErrProjectGroupReserved
	}
	var count int64
	err := global.GVA_DB.Model(&hostrule.ProjectGroup{}).Where("LOWER(name) = LOWER(?) AND id <> ?", group.Name, group.ID).Count(&count).Error
	if err != nil {
		return err
	}
	if count > 0 {
		return ErrProjectGroupDuplicate
	}
	return nil
}

func (s *ProjectGroupService) CreateProjectGroup(group *hostrule.ProjectGroup) (err error) {
	writeMu.Lock()
	defer writeMu.Unlock()
	group.ID = 0
	if err = normalizeProjectGroup(group); err != nil {
		return err
	}
	var total int64
	if err = global.GVA_DB.Model(&hostrule.ProjectGroup{}).Count(&total).Error; err != nil {
		return err
	}
	if total >= maxProjectGroups {
		return ErrProjectGroupLimit
	}
	return global.GVA_DB.Create(group).Error
}

func (s *ProjectGroupService) UpdateProjectGroup(group hostrule.ProjectGroup) (err error) {
	writeMu.Lock()
	defer writeMu.Unlock()
	if _, err = s.GetProjectGroup(group.ID); err != nil {
		return err
	}
	if err = normalizeProjectGroup(&group); err != nil {
		return err
	}
	return global.GVA_DB.Model(&hostrule.ProjectGroup{}).Where("id = ?", group.ID).Update("name", group.Name).Error
}

func (s *ProjectGroupService) DeleteProjectGroup(id uint) (err error) {
	writeMu.Lock()
	defer writeMu.Unlock()
	if _, err = s.GetProjectGroup(id); err != nil {
		return err
	}
	var hosts int64
	if err = global.GVA_DB.Model(&hostrule.Host{}).Where("project_group_id = ?", id).Count(&hosts).Error; err != nil {
		return err
	}
	if hosts > 0 {
		return ErrProjectGroupInUse
	}
	return global.GVA_DB.Delete(&hostrule.ProjectGroup{}, id).Error
}

func (s *ProjectGroupService) GetProjectGroup(id uint) (group hostrule.ProjectGroup, err error) {
	err = global.GVA_DB.First(&group, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = ErrProjectGroup
	}
	return group, err
}

func (s *ProjectGroupService) GetProjectGroupInfoList(info hostruleReq.ProjectGroupSearch) (list []hostrule.ProjectGroup, total int64, err error) {
	db := global.GVA_DB.Model(&hostrule.ProjectGroup{})
	if info.Keyword != "" {
		db = db.Where("name LIKE ?", "%"+info.Keyword+"%")
	}
	if err = db.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err = db.Scopes(info.Paginate()).Order("id").Find(&list).Error
	return list, total, err
}

func projectGroupExists(id uint) error {
	if id == 0 {
		return nil
	}
	_, err := (&ProjectGroupService{}).GetProjectGroup(id)
	return err
}
