package response

import "hostrules/server/model/hostrule"

type SecurityGroupResponse struct {
	hostrule.SecurityGroup
	IngressRules int64 `json:"ingressRules"`
	EgressRules  int64 `json:"egressRules"`
	Hosts        int64 `json:"hosts"`
}

const (
	RuleSourceHost  = "host"
	RuleSourceGroup = "securityGroup"
)

type EffectiveRule struct {
	hostrule.SecurityRule
	Source            string `json:"source"` // host 为主机自定义规则，securityGroup 为安全组规则
	SecurityGroupName string `json:"securityGroupName"`
}

// EffectiveRules 主机合并后实际执行的规则，按匹配顺序排列
type EffectiveRules struct {
	Filtering bool            `json:"filtering"`
	Rules     []EffectiveRule `json:"rules"`
	Revision  uint64          `json:"revision"`
}
