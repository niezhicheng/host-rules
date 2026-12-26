import request from '@/utils/http'

export interface AuditEvent {
  ID: number
  agentId: string
  time: string
  serial: number
  type: string
  result?: string
  account?: string
  address?: string
  executable?: string
  summary?: string
}

export function getAuditEventList(agentId: string, after: number, signal: AbortSignal) {
  return request.get<{ cursor: number; list: AuditEvent[]; reset: boolean }>({
    url: '/api/audit/getAuditEventList',
    params: { agentId, after },
    showErrorMessage: false,
    signal
  })
}
