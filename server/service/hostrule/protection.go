package hostrule

import (
	"errors"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"
	hostruleReq "hostrules/server/model/hostrule/request"
	hostruleRes "hostrules/server/model/hostrule/response"

	"gorm.io/gorm"
	wire "hostrules/pkg/hostrule"
)

type ProtectionService struct{}

// FindProtection returns the host's anti-attack settings, or the defaults when none are saved.
func (s *ProtectionService) FindProtection(hostID uint) (res hostruleRes.ProtectionResponse, err error) {
	if _, err = (&HostService{}).GetHost(hostID); err != nil {
		return res, err
	}
	var row hostrule.HostProtection
	err = global.GVA_DB.Where("host_id = ?", hostID).First(&row).Error
	switch {
	case err == nil:
		res.Config = row.Protection
	case errors.Is(err, gorm.ErrRecordNotFound):
		res.Config = wire.DefaultProtection()
	default:
		return res, err
	}
	res.Revision, err = currentRevision(global.GVA_DB)
	return res, err
}

func (s *ProtectionService) SaveProtection(r hostruleReq.SaveProtection) (revision uint64, err error) {
	if err = r.Protection.Validate(); err != nil {
		return 0, err
	}
	writeMu.Lock()
	defer writeMu.Unlock()
	if _, err = (&HostService{}).GetHost(r.HostID); err != nil {
		return 0, err
	}
	var row hostrule.HostProtection
	err = global.GVA_DB.Where("host_id = ?", r.HostID).First(&row).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}
	if err == nil && row.Protection == r.Protection {
		return currentRevision(global.GVA_DB)
	}
	row.HostID, row.Protection = r.HostID, r.Protection
	if err = changePolicy(func(tx *gorm.DB) error { return tx.Save(&row).Error }); err != nil {
		return 0, err
	}
	return currentRevision(global.GVA_DB)
}
