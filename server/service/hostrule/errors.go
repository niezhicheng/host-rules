package hostrule

import (
	"errors"
	"fmt"

	wire "hostrules/pkg/hostrule"
)

const (
	maxProjectGroups  = 256
	maxHosts          = 2048
	maxSecurityGroups = 512
	maxRulesPerGroup  = 200
	maxRulesPerHost   = 200
	maxGroupsPerHost  = 5
)

var (
	ErrProjectGroup          = errors.New("项目组不存在")
	ErrProjectGroupName      = errors.New("项目组名称须为 1 到 80 个字符")
	ErrProjectGroupDuplicate = errors.New("项目组名称已存在")
	ErrProjectGroupReserved  = errors.New("默认分组是系统名称，不能用作项目组名称")
	ErrProjectGroupInUse     = errors.New("项目组仍有关联主机")
	ErrProjectGroupLimit     = fmt.Errorf("项目组最多 %d 个", maxProjectGroups)

	ErrHost          = errors.New("主机不存在")
	ErrHostID        = errors.New("主机 ID 格式无效")
	ErrHostDuplicate = errors.New("主机 ID 已存在")
	ErrHostLimit     = fmt.Errorf("主机最多注册 %d 台", maxHosts)
	ErrPlatform      = errors.New("主机平台不匹配")

	ErrSecurityGroup          = errors.New("安全组不存在")
	ErrSecurityGroupInUse     = errors.New("安全组仍有关联主机，请先移出主机")
	ErrDefaultSecurityGroup   = errors.New("默认安全组不能删除")
	ErrSecurityGroupLimit     = fmt.Errorf("安全组最多 %d 个", maxSecurityGroups)
	ErrSecurityGroupDuplicate = errors.New("安全组名称已存在")
	ErrSecurityRule           = errors.New("规则不存在")
	ErrGroupRuleLimit         = fmt.Errorf("每个安全组最多 %d 条规则", maxRulesPerGroup)
	ErrHostGroupLimit         = fmt.Errorf("每台主机最多引用 %d 个安全组", maxGroupsPerHost)
	ErrHostRuleLimit          = fmt.Errorf("主机规则与所引用安全组的规则合并后，每个方向最多 %d 条", wire.MaxRulesPerDirection)
	ErrDuplicateRule          = errors.New("安全组中已存在相同的规则")
	ErrRuleGroupChange        = errors.New("规则不能移动到其他安全组")

	ErrHostRule          = errors.New("主机规则不存在")
	ErrHostOwnRuleLimit  = fmt.Errorf("每台主机最多 %d 条自定义规则", maxRulesPerHost)
	ErrDuplicateHostRule = errors.New("主机中已存在相同的规则")
	ErrRuleHostChange    = errors.New("规则不能移动到其他主机")
)
