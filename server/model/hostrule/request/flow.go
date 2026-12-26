package request

type FlowFilter struct {
	AgentID        string `json:"agentId" form:"agentId" binding:"omitempty,max=64"`
	ProjectGroupID *uint  `json:"projectGroupId" form:"projectGroupId"`
	Direction      string `json:"direction" form:"direction" binding:"omitempty,oneof=inbound outbound"`
}

type FlowSearch struct {
	FlowFilter
	After uint64 `json:"after" form:"after"` // 上一页返回的游标
	Wait  bool   `json:"wait" form:"wait"`   // 没有新记录时最多等待 20 秒
}

type TopologySearch struct {
	FlowFilter
	Minutes int `json:"minutes" form:"minutes" binding:"omitempty,oneof=5 15 60"`
}
