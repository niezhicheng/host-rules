import request from '@/utils/http'

export interface IngressProtection {
  enabled: boolean
  synSource: number
  synTotal: number
  udpSource: number
  udpTotal: number
  icmpSource: number
  icmpTotal: number
  scanTargets: number
}

const path = '/api/protection'

export function getProtection(hostId: number) {
  return request.get<{ config: IngressProtection; revision: number }>({
    url: `${path}/findProtection`,
    params: { hostId }
  })
}

export function saveProtection(hostId: number, data: IngressProtection) {
  return request.put<{ revision: number }>({
    url: `${path}/saveProtection`,
    data: { ...data, hostId }
  })
}
