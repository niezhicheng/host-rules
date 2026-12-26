package hostrule

import "hostrules/server/global"

// SSHHostKey 首次通过 SSH 安装时记录的目标主机密钥指纹
type SSHHostKey struct {
	global.GVA_MODEL
	Address     string `json:"address" gorm:"column:address;size:260;uniqueIndex;not null;comment:主机地址和端口"`
	Fingerprint string `json:"fingerprint" gorm:"column:fingerprint;size:64;not null;comment:SHA256 指纹"`
}

func (SSHHostKey) TableName() string {
	return "hr_ssh_host_keys"
}
