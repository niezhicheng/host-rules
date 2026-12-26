import request from '@/utils/http'

export interface HostFlow {
  ID: number
  agentId: string
  projectGroupId: number
  time: string
  direction: 'inbound' | 'outbound'
  outcome: 'established' | 'allowed' | 'blocked'
  protocol: string
  localAddress: string
  localPort: number
  remoteAddress: string
  remotePort: number
  application?: string
}

export interface FlowFilter {
  agentId?: string
  projectGroupId?: number
  direction?: HostFlow['direction']
}

export function getFlowList(filter: FlowFilter, after: number, wait: boolean, signal: AbortSignal) {
  return request.get<{ cursor: number; list: HostFlow[]; reset: boolean }>({
    url: '/api/flow/getFlowList',
    params: { ...filter, after, wait },
    timeout: 28_000,
    showErrorMessage: false,
    signal
  })
}
