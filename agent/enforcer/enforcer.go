package enforcer

import (
	"errors"

	"hostrules/pkg/hostrule"
)

// ErrNotImplemented is reported on platforms without a security group backend.
var ErrNotImplemented = errors.New("此平台的 Agent 尚未实现安全组执行，规则仅作预览")

// Backend enforces a host's merged security group rules. Replace with Filtering false stops filtering.
type Backend interface {
	Replace(hostrule.Policy) error
	Close() error
}
