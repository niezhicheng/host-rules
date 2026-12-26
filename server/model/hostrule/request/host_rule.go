package request

import "hostrules/server/model/common/request"

type HostRuleSearch struct {
	request.PageInfo
	HostID uint `json:"hostId" form:"hostId" binding:"required"`
}
