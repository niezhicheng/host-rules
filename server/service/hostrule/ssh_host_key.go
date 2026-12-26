package hostrule

import (
	"errors"

	"hostrules/server/global"
	"hostrules/server/model/hostrule"

	"gorm.io/gorm"
)

// trustSSHHostKey pins the first key seen for an address and port, and rejects a different key later.
func trustSSHHostKey(address, fingerprint string) error {
	writeMu.Lock()
	defer writeMu.Unlock()
	var key hostrule.SSHHostKey
	err := global.GVA_DB.Where("address = ?", address).First(&key).Error
	switch {
	case err == nil:
		if key.Fingerprint != fingerprint {
			return ErrFingerprint
		}
		return nil
	case errors.Is(err, gorm.ErrRecordNotFound):
		if err := global.GVA_DB.Create(&hostrule.SSHHostKey{Address: address, Fingerprint: fingerprint}).Error; err != nil {
			return ErrSSHHostKeyStore
		}
		return nil
	default:
		return ErrSSHHostKeyStore
	}
}
