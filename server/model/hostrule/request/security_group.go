package request

import "hostrules/server/model/common/request"

type SecurityGroupSearch struct {
	request.PageInfo
}

type SecurityRuleSearch struct {
	request.PageInfo
	SecurityGroupID uint `json:"securityGroupId" form:"securityGroupId" binding:"required"`
}

type EffectiveRuleSearch struct {
	HostID uint `json:"hostId" form:"hostId" binding:"required"`
}
