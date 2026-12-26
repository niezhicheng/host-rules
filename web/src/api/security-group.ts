import request from '@/utils/http'
import { allPageSize, type Model, type PageQuery, type PageResult } from '@/api/host-rule'

export type RuleDirection = 'ingress' | 'egress'
export type RuleAction = 'allow' | 'deny'
export type RuleProtocol = 'all' | 'tcp' | 'udp' | 'icmp'

export interface SecurityGroup extends Model {
  name: string
  description: string
  isDefault: boolean
}

export interface SecurityGroupSummary extends SecurityGroup {
  ingressRules: number
  egressRules: number
  hosts: number
}

/** 安全组规则和主机规则共有的匹配字段 */
export interface RuleFields {
  direction: RuleDirection
  action: RuleAction
  priority: number
  protocol: RuleProtocol
  portFrom: number
  portTo: number
  cidr: string
  description: string
}

export interface SecurityRuleInput extends RuleFields {
  securityGroupId: number
}

export interface SecurityRule extends Model, SecurityRuleInput {}

export interface HostRuleInput extends RuleFields {
  hostId: number
}

export interface HostRule extends Model, HostRuleInput {}

/** 规则归属：安全组或单台主机 */
export type RuleOwner = { kind: 'group'; id: number } | { kind: 'host'; id: number }

export interface EffectiveRule extends SecurityRule {
  source: 'host' | 'securityGroup'
  securityGroupName: string
}

export interface EffectiveRules {
  filtering: boolean
  rules: EffectiveRule[]
  revision: number
}

export const maxGroupsPerHost = 5
export const maxRulesPerGroup = 200
export const maxRulesPerHost = 200

const groupPath = '/api/securityGroup'
const rulePath = '/api/securityRule'
const hostRulePath = '/api/hostRule'

export function getSecurityGroupList(params: PageQuery = {}) {
  return request.get<PageResult<SecurityGroupSummary>>({
    url: `${groupPath}/getSecurityGroupList`,
    params: { pageSize: allPageSize, ...params }
  })
}

export function findSecurityGroup(ID: number) {
  return request.get<SecurityGroup>({ url: `${groupPath}/findSecurityGroup`, params: { ID } })
}

export function saveSecurityGroup(data: Pick<SecurityGroup, 'name' | 'description'>, ID?: number) {
  return ID
    ? request.put<SecurityGroup>({ url: `${groupPath}/updateSecurityGroup`, data: { ...data, ID } })
    : request.post<SecurityGroup>({ url: `${groupPath}/createSecurityGroup`, data })
}

export function deleteSecurityGroup(ID: number) {
  return request.del<void>({ url: `${groupPath}/deleteSecurityGroup`, data: { ID } })
}

export function getSecurityRuleList(securityGroupId: number) {
  return request.get<PageResult<SecurityRule>>({
    url: `${rulePath}/getSecurityRuleList`,
    params: { securityGroupId, pageSize: maxRulesPerGroup }
  })
}

export function saveSecurityRule(data: SecurityRuleInput, ID?: number) {
  return ID
    ? request.put<SecurityRule>({ url: `${rulePath}/updateSecurityRule`, data: { ...data, ID } })
    : request.post<SecurityRule>({ url: `${rulePath}/createSecurityRule`, data })
}

export function deleteSecurityRule(ID: number) {
  return request.del<void>({ url: `${rulePath}/deleteSecurityRule`, data: { ID } })
}

export function getHostRuleList(hostId: number) {
  return request.get<PageResult<HostRule>>({
    url: `${hostRulePath}/getHostRuleList`,
    params: { hostId, pageSize: maxRulesPerHost }
  })
}

export function saveHostRule(data: HostRuleInput, ID?: number) {
  return ID
    ? request.put<HostRule>({ url: `${hostRulePath}/updateHostRule`, data: { ...data, ID } })
    : request.post<HostRule>({ url: `${hostRulePath}/createHostRule`, data })
}

export function deleteHostRule(ID: number) {
  return request.del<void>({ url: `${hostRulePath}/deleteHostRule`, data: { ID } })
}

export function getEffectiveRules(hostId: number) {
  return request.get<EffectiveRules>({ url: `${rulePath}/getEffectiveRules`, params: { hostId } })
}

export function setHostSecurityGroups(ID: number, securityGroupIds: number[]) {
  return request.put<void>({
    url: '/api/host/setHostSecurityGroups',
    data: { ID, securityGroupIds }
  })
}

export const protocolLabels: Record<RuleProtocol, string> = {
  all: '全部协议',
  tcp: 'TCP',
  udp: 'UDP',
  icmp: 'ICMP'
}

export function portLabel(rule: Pick<RuleFields, 'protocol' | 'portFrom' | 'portTo'>) {
  if (rule.protocol === 'all' || rule.protocol === 'icmp') return '全部'
  if (rule.portFrom === rule.portTo) return String(rule.portFrom)
  return `${rule.portFrom}-${rule.portTo}`
}

export function cidrLabel(cidr: string) {
  return cidr === '::/0' || cidr === '0.0.0.0/0' ? `${cidr}（全部）` : cidr
}
