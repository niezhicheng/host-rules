<template>
  <section class="policy-page">
    <header class="policy-heading">
      <div>
        <ElButton link @click="router.push({ name: 'HostAgentList' })">← 返回主机列表</ElButton>
        <h1>{{ host?.hostname || host?.agentId || '主机详情' }}</h1>
        <p>{{ host?.agentId }}</p>
      </div>
      <div class="policy-actions">
        <ElButton :loading="loading" @click="loadHost">刷新</ElButton>
      </div>
    </header>

    <ElAlert
      v-if="missing"
      type="warning"
      :closable="false"
      title="未找到该主机，可能尚未注册或已被删除。"
    />
    <template v-else-if="host">
      <div class="host-overview" aria-label="主机概览">
        <div class="art-card policy-metric">
          <span>在线状态</span>
          <strong>
            <ElTag :type="online ? 'success' : 'info'">
              {{ host.lastSeen ? (online ? '在线' : '离线') : '未连接' }}
            </ElTag>
          </strong>
          <small>{{ host.lastSeen ? new Date(host.lastSeen).toLocaleString() : '—' }}</small>
        </div>
        <div class="art-card policy-metric">
          <span>平台</span>
          <strong>{{ platformLabel(host.platform) }}</strong>
          <small>连接采集：{{ telemetryLabel }}</small>
          <small>安全审计：{{ auditLabel }}</small>
        </div>
        <div class="art-card policy-metric">
          <span>项目组</span>
          <strong>{{ groupNames.get(host.projectGroupId) ?? '默认分组' }}</strong>
        </div>
      </div>

      <div class="art-card policy-panel">
        <ElTabs v-model="tab">
          <ElTabPane label="入方向" name="ingress">
            <DirectionPanel :host="host" direction="ingress" @changed="loadHost" />
          </ElTabPane>
          <ElTabPane label="出方向" name="egress" lazy>
            <DirectionPanel :host="host" direction="egress" @changed="loadHost" />
          </ElTabPane>
          <ElTabPane label="抗攻击防护" name="inbound" lazy>
            <InboundProtection :host="host" @changed="loadHost" />
          </ElTabPane>
          <ElTabPane label="连接记录" name="flows" lazy>
            <HostFlowList :agent-id="host.agentId" />
          </ElTabPane>
          <ElTabPane label="安全审计" name="audit" lazy>
            <AuditPanel :host="host" />
          </ElTabPane>
        </ElTabs>
      </div>
    </template>
  </section>
</template>

<script setup lang="ts">
  import { findHost, getProjectGroupList, type Host, type ProjectGroup } from '@/api/host-rule'
  import HostFlowList from '../flows/index.vue'
  import DirectionPanel from './components/direction-panel.vue'
  import InboundProtection from './components/inbound-protection.vue'
  import AuditPanel from './components/audit-panel.vue'

  defineOptions({ name: 'HostDetail' })

  const route = useRoute()
  const router = useRouter()
  const hostId = computed(() => {
    const id = route.query.id
    return typeof id === 'string' && /^[1-9][0-9]*$/.test(id) ? Number(id) : 0
  })
  const tab = ref<'ingress' | 'egress' | 'inbound' | 'flows' | 'audit'>('ingress')
  const host = ref<Host>()
  const groups = ref<ProjectGroup[]>([])
  const loading = ref(false)
  const missing = ref(false)
  const now = ref(Date.now())
  let timer: number | undefined

  const groupNames = computed(() => new Map(groups.value.map((group) => [group.ID, group.name])))
  const online = computed(
    () => !!host.value?.lastSeen && now.value - Date.parse(host.value.lastSeen) < 120_000
  )
  const telemetryLabel = computed(() => {
    const status = host.value?.telemetryStatus
    if (status === 'active') {
      const dropped = host.value?.telemetryDropped
      return dropped ? `正常，丢弃 ${dropped} 条` : '正常'
    }
    if (status === 'disabled') return '未启用'
    if (status?.startsWith('unsupported')) return '不支持'
    return status ? '未上报' : '—'
  })
  const auditLabel = computed(() => {
    const status = host.value?.auditStatus
    if (status === 'missing') return '请安装auditd'
    if (status === 'stopped') return '未启动'
    if (status === 'running') {
      const count = host.value?.audit?.rules?.length ?? 0
      return count ? `已启用 · ${count} 条规则` : '已启用 · 无规则'
    }
    return status ? '未上报' : '—'
  })

  function platformLabel(platform: string) {
    if (platform === 'linux') return 'Linux'
    if (platform === 'windows') return 'Windows'
    if (platform === 'darwin') return 'macOS'
    return platform || '—'
  }

  async function loadHost() {
    if (loading.value || !hostId.value) return
    loading.value = true
    now.value = Date.now()
    try {
      host.value = await findHost(hostId.value)
      missing.value = false
    } catch {
      // Keep the last report on screen; a host that never loaded is reported missing.
      missing.value = !host.value
    } finally {
      loading.value = false
    }
  }

  watch(
    hostId,
    (id) => {
      host.value = undefined
      missing.value = !id
      tab.value = 'ingress'
      void loadHost()
    },
    { immediate: true }
  )

  onMounted(async () => {
    timer = window.setInterval(() => void loadHost(), 10_000)
    try {
      groups.value = (await getProjectGroupList()).list
    } catch {
      // Group names fall back to "默认分组".
    }
  })
  onUnmounted(() => window.clearInterval(timer))
</script>

<style scoped src="../policy.css"></style>
<style scoped>
  .policy-heading h1 {
    margin-top: 6px;
  }

  .host-overview {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 14px;
  }

  .host-overview .policy-metric strong {
    font-size: 20px;
  }

  .host-overview small {
    display: block;
    color: var(--art-gray-600);
    font-size: 12px;
  }

  @media (max-width: 900px) {
    .host-overview {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
