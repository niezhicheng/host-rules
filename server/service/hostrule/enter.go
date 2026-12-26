package hostrule

type ServiceGroup struct {
	ProjectGroupService
	HostService
	SecurityGroupService
	SecurityRuleService
	HostRuleService
	ProtectionService
	AgentService
	FlowService
	AuditService
	DeployService
}
