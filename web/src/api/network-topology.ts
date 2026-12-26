import request from '@/utils/http'
import type { FlowFilter, HostFlow } from '@/api/host-flows'

export interface TopologyNode {
  id: string
  label: string
  kind: 'host' | 'local' | 'external'
  agentId?: string
  hostId?: number
  address?: string
  telemetryStatus?: string
  auditStatus?: string
  online: boolean
  records: number
}

export interface TopologyLink {
  source: string
  target: string
  records: number
  blocked: number
}

export interface NetworkTopology {
  generatedAt: string
  summary: { hosts: number; online: number; inbound: number; outbound: number; blocked: number }
  nodes: TopologyNode[]
  links: TopologyLink[]
  latest: HostFlow[]
  truncated: boolean
}

export function getTopology(filter: FlowFilter & { minutes: number }, signal: AbortSignal) {
  return request.get<NetworkTopology>({
    url: '/api/flow/getTopology',
    params: filter,
    signal,
    showErrorMessage: false
  })
}
