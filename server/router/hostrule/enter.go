package hostrule

import v1 "hostrules/server/api/v1"

type RouterGroup struct {
	ProjectGroupRouter
	HostRouter
	SecurityGroupRouter
	SecurityRuleRouter
	HostRuleRouter
	ProtectionRouter
	FlowRouter
	AuditRouter
}

var (
	projectGroupApi  = v1.ApiGroupApp.HostruleApiGroup.ProjectGroupApi
	hostApi          = v1.ApiGroupApp.HostruleApiGroup.HostApi
	securityGroupApi = v1.ApiGroupApp.HostruleApiGroup.SecurityGroupApi
	securityRuleApi  = v1.ApiGroupApp.HostruleApiGroup.SecurityRuleApi
	hostRuleApi      = v1.ApiGroupApp.HostruleApiGroup.HostRuleApi
	protectionApi    = v1.ApiGroupApp.HostruleApiGroup.ProtectionApi
	flowApi          = v1.ApiGroupApp.HostruleApiGroup.FlowApi
	auditApi         = v1.ApiGroupApp.HostruleApiGroup.AuditApi
)
