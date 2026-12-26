import request from '@/utils/http'

/** gin-vue-admin 分页结果 */
export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}

export interface PageQuery {
  page?: number
  pageSize?: number
  keyword?: string
}

/** 下拉选择等需要全量数据时使用的页大小，等于后端 MaxPageSize */
export const allPageSize = 2048

export interface Model {
  ID: number
  CreatedAt: string
  UpdatedAt: string
}

export interface AuditPolicy {
  enabled: string
  failure: string
  backlogLimit: string
  lost: string
  rules: string[]
  truncated: boolean
}

export interface ProtectionStatus {
  status: string
  interface: string
  syn: number
  udp: number
  icmp: number
  scan: number
  connection: number
}

export interface Host extends Model {
  agentId: string
  projectGroupId: number
  platform: 'linux' | 'windows'
  securityGroupIds: number[]
  hostname: string
  transport: '' | 'grpc'
  telemetryStatus: string
  telemetryDropped: number
  auditStatus: string
  audit: AuditPolicy
  lastSeen: string | null
  protection: ProtectionStatus
}

export interface HostQuery extends PageQuery {
  projectGroupId?: number
  securityGroupId?: number
}

export interface ProjectGroup extends Model {
  name: string
}

export interface HostRegistration {
  agentId: string
  projectGroupId: number
  platform: 'linux' | 'windows'
}

export interface Enrollment extends Model, HostRegistration {}

export interface HostIdentity {
  agentId: string
  certificate: string
  key: string
  ca: string
}

export interface LinuxInstall {
  agentId: string
  host: string
  port: number
  user: string
  password: string
  fingerprint?: string
  server: string
  cgroup?: string
  xdpInterface?: string
}

const groupPath = '/api/projectGroup'
const hostPath = '/api/host'

export function getHostList(params: HostQuery = {}) {
  return request.get<PageResult<Host>>({
    url: `${hostPath}/getHostList`,
    params: { pageSize: allPageSize, ...params }
  })
}

export function findHost(ID: number) {
  return request.get<Host>({ url: `${hostPath}/findHost`, params: { ID } })
}

export function getProjectGroupList(params: PageQuery = {}) {
  return request.get<PageResult<ProjectGroup>>({
    url: `${groupPath}/getProjectGroupList`,
    params: { pageSize: allPageSize, ...params }
  })
}

export function saveProjectGroup(name: string, ID?: number) {
  return ID
    ? request.put<ProjectGroup>({ url: `${groupPath}/updateProjectGroup`, data: { ID, name } })
    : request.post<ProjectGroup>({ url: `${groupPath}/createProjectGroup`, data: { name } })
}

export function deleteProjectGroup(ID: number) {
  return request.del<void>({ url: `${groupPath}/deleteProjectGroup`, data: { ID } })
}

export function registerHost(data: HostRegistration) {
  return request.post<Enrollment>({ url: `${hostPath}/registerHost`, data })
}

export function moveHost(ID: number, projectGroupId: number) {
  return request.put<void>({ url: `${hostPath}/moveHost`, data: { ID, projectGroupId } })
}

export function installLinux(data: LinuxInstall) {
  return request.post<void>({ url: `${hostPath}/installLinux`, timeout: 78_000, data })
}

export function getAgentCertificate() {
  return request.get<{ ca: string }>({ url: `${hostPath}/getAgentCertificate` })
}

export function issueHostIdentity(agentId: string) {
  return request.post<HostIdentity>({ url: `${hostPath}/issueHostIdentity`, data: { agentId } })
}
