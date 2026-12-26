package hostrule

import "hostrules/server/service"

type ApiGroup struct {
	ProjectGroupApi
	HostApi
	SecurityGroupApi
	SecurityRuleApi
	HostRuleApi
	ProtectionApi
	FlowApi
	AuditApi
}

var (
	projectGroupService  = service.ServiceGroupApp.HostruleServiceGroup.ProjectGroupService
	hostService          = service.ServiceGroupApp.HostruleServiceGroup.HostService
	securityGroupService = service.ServiceGroupApp.HostruleServiceGroup.SecurityGroupService
	securityRuleService  = service.ServiceGroupApp.HostruleServiceGroup.SecurityRuleService
	hostRuleService      = service.ServiceGroupApp.HostruleServiceGroup.HostRuleService
	protectionService    = service.ServiceGroupApp.HostruleServiceGroup.ProtectionService
	flowService          = service.ServiceGroupApp.HostruleServiceGroup.FlowService
	auditService         = service.ServiceGroupApp.HostruleServiceGroup.AuditService
	deployService        = service.ServiceGroupApp.HostruleServiceGroup.DeployService
)
