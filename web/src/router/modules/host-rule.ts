import type { AppRouteRecord } from '@/types/router'

export const hostRuleRoutes: AppRouteRecord[] = [
  {
    path: '/host-rule/topology',
    name: 'NetworkTopology',
    component: '/host-rule/topology',
    meta: { title: '网络拓扑', icon: 'ri:node-tree' }
  },
  {
    path: '/host-rule/groups',
    name: 'ProjectGroupList',
    component: '/host-rule/groups',
    meta: { title: '项目组', icon: 'ri:folder-line', roles: ['R_SUPER'] }
  },
  {
    path: '/host-rule/hosts',
    name: 'HostAgentList',
    component: '/host-rule/hosts',
    meta: { title: '主机列表', icon: 'ri:computer-line', roles: ['R_SUPER'] }
  },
  {
    path: '/host-rule/host-detail',
    name: 'HostDetail',
    component: '/host-rule/host-detail',
    meta: {
      title: '主机详情',
      isHide: true,
      activePath: '/host-rule/hosts',
      roles: ['R_SUPER']
    }
  },
  {
    path: '/host-rule/security-groups',
    name: 'SecurityGroupList',
    component: '/host-rule/security-groups',
    meta: { title: '安全组', icon: 'ri:shield-check-line', roles: ['R_SUPER'] }
  },
  {
    path: '/host-rule/security-group-detail',
    name: 'SecurityGroupDetail',
    component: '/host-rule/security-group-detail',
    meta: {
      title: '安全组详情',
      isHide: true,
      activePath: '/host-rule/security-groups',
      roles: ['R_SUPER']
    }
  },
  {
    path: '/host-rule/flows',
    name: 'HostFlowList',
    component: '/host-rule/flows',
    meta: { title: '连接记录', icon: 'ri:route-line' }
  },
  {
    path: '/host-rule/settings',
    name: 'SystemSettings',
    component: '/host-rule/settings',
    meta: { title: '系统设置', icon: 'ri:settings-3-line', roles: ['R_SUPER'] }
  }
]
