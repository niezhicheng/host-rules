<template>
  <section class="policy-page">
    <header class="policy-heading">
      <div>
        <h1>网络拓扑</h1>
        <p>查看已接入主机的网络连接关系与拒绝记录。</p>
      </div>
      <div class="policy-actions topology-filters">
        <ElSelect v-model="group" aria-label="项目组">
          <ElOption label="全部项目组" :value="-1" />
          <ElOption label="默认分组" :value="0" />
          <ElOption v-for="item in groups" :key="item.ID" :label="item.name" :value="item.ID" />
        </ElSelect>
        <ElSelect v-model="host" aria-label="主机" placeholder="全部主机" filterable>
          <ElOption label="全部主机" value="" />
          <ElOption
            v-for="item in filteredHosts"
            :key="item.ID"
            :label="item.agentId"
            :value="item.agentId"
          />
        </ElSelect>
        <ElSelect v-model="direction" aria-label="连接方向" placeholder="全部方向">
          <ElOption label="全部方向" value="" />
          <ElOption label="入方向" value="inbound" />
          <ElOption label="出方向" value="outbound" />
        </ElSelect>
        <ElSelect v-model="minutes" aria-label="时间范围">
          <ElOption label="最近 5 分钟" :value="5" />
          <ElOption label="最近 15 分钟" :value="15" />
          <ElOption label="最近 60 分钟" :value="60" />
        </ElSelect>
        <ElButton :loading="loading" @click="load">刷新</ElButton>
      </div>
    </header>

    <div class="topology-metrics">
      <div v-for="metric in metrics" :key="metric.label" class="art-card policy-metric">
        <span>{{ metric.label }}</span>
        <strong>{{ metric.value }}</strong>
      </div>
    </div>

    <ElAlert
      v-if="failed"
      title="暂时无法读取网络拓扑，页面会自动重试。"
      type="warning"
      show-icon
      :closable="false"
    />
    <div class="topology-grid">
      <div class="art-card topology-card topology-canvas">
        <header class="topology-card-heading">
          <h2>连接关系</h2>
          <span v-if="snapshot"
            >更新于 {{ new Date(snapshot.generatedAt).toLocaleTimeString() }}</span
          >
        </header>
        <div class="network-canvas">
          <NetworkGraph
            v-if="snapshot?.nodes.length"
            :nodes="snapshot.nodes"
            :links="snapshot.links"
            :selected="selected"
            @select="selected = $event"
          />
          <div v-else class="network-empty">
            <template v-if="snapshot">
              <span>当前筛选条件下暂无可绘制的主机</span>
              <RouterLink :to="{ name: 'HostAgentList' }">前往主机列表</RouterLink>
            </template>
            <span v-else>正在加载网络拓扑</span>
          </div>
        </div>
        <div class="topology-legend" aria-label="拓扑图图例">
          <span><i class="legend-host" />受管主机</span>
          <span><i class="legend-local" />内网／回环对端</span>
          <span><i class="legend-external" />外部对端</span>
          <span><i class="legend-blocked" />包含拒绝记录</span>
        </div>
        <p v-if="snapshot?.truncated" class="topology-caption"
          >图中优先显示记录最多的节点和连接，可缩小筛选范围。</p
        >
      </div>

      <aside class="art-card topology-card topology-details">
        <header class="topology-card-heading"><h2>节点详情</h2></header>
        <template v-if="node">
          <div class="selected-node">
            <ElTag :type="node.kind === 'host' ? 'primary' : 'info'" effect="plain">{{
              kindLabel[node.kind]
            }}</ElTag>
            <strong>{{ node.label }}</strong>
          </div>
          <dl class="node-summary">
            <div v-if="node.agentId"
              ><dt>主机标识</dt
              ><dd
                ><RouterLink :to="{ name: 'HostDetail', query: { id: node.hostId } }">{{
                  node.agentId
                }}</RouterLink></dd
              ></div
            >
            <div v-if="node.address"
              ><dt>观测地址</dt><dd>{{ node.address }}</dd></div
            >
            <div v-if="node.kind === 'host'"
              ><dt>在线状态</dt><dd>{{ node.online ? '在线' : '离线' }}</dd></div
            >
            <div
              ><dt>连接记录</dt><dd>{{ node.records.toLocaleString() }}</dd></div
            >
            <div v-if="node.kind === 'host'">
              <dt>连接采集</dt>
              <dd
                ><ElTooltip :content="node.telemetryStatus || '等待主机上报'">
                  <span>{{ captureLabel(node.telemetryStatus) }}</span>
                </ElTooltip></dd
              >
            </div>
            <div v-if="node.kind === 'host'">
              <dt>安全审计</dt>
              <dd>{{ auditLabel(node.auditStatus) }}</dd>
            </div>
          </dl>
          <div v-if="related.length" class="node-edges">
            <div v-for="edge in related" :key="edge.key">
              <span>{{ edge.label }}</span>
              <strong>{{ edge.records }}</strong>
            </div>
          </div>
          <p v-else class="topology-caption">所选时间范围内暂无连接。</p>
        </template>
        <p v-else class="topology-caption">选择图中的主机或对端，查看连接数量和方向。</p>
      </aside>
    </div>

    <div class="art-card topology-card">
      <header class="topology-card-heading"><h2>最近连接</h2></header>
      <ElTable :data="snapshot?.latest ?? []" row-key="id" empty-text="当前筛选条件下暂无连接记录">
        <ElTableColumn label="时间" min-width="95">
          <template #default="{ row }">{{ new Date(row.time).toLocaleTimeString() }}</template>
        </ElTableColumn>
        <ElTableColumn prop="agentId" label="主机" min-width="130" show-overflow-tooltip />
        <ElTableColumn label="方向" width="96">
          <template #default="{ row }">{{
            row.direction === 'inbound' ? '入方向' : '出方向'
          }}</template>
        </ElTableColumn>
        <ElTableColumn prop="protocol" label="协议" width="72" />
        <ElTableColumn label="本地地址" min-width="160" show-overflow-tooltip>
          <template #default="{ row }">{{ endpoint(row.localAddress, row.localPort) }}</template>
        </ElTableColumn>
        <ElTableColumn label="远端地址" min-width="160" show-overflow-tooltip>
          <template #default="{ row }">{{ endpoint(row.remoteAddress, row.remotePort) }}</template>
        </ElTableColumn>
      </ElTable>
    </div>
  </section>
</template>

<script setup lang="ts">
  import { getTopology, type NetworkTopology, type TopologyNode } from '@/api/network-topology'
  import { getHostList, getProjectGroupList, type Host, type ProjectGroup } from '@/api/host-rule'
  import type { HostFlow } from '@/api/host-flows'
  import NetworkGraph from './network-graph.vue'

  defineOptions({ name: 'NetworkTopology' })

  const groups = ref<ProjectGroup[]>([])
  const hosts = ref<Host[]>([])
  const group = ref(-1)
  const host = ref('')
  const direction = ref<'' | HostFlow['direction']>('')
  const minutes = ref(15)
  const selected = ref('')
  const snapshot = shallowRef<NetworkTopology>()
  const loading = ref(false)
  const failed = ref(false)
  let request: AbortController | undefined
  let timer: number | undefined

  const kindLabel = { host: '受管主机', local: '内网／回环对端', external: '外部对端' }
  const filteredHosts = computed(() =>
    hosts.value.filter((item) => group.value < 0 || item.projectGroupId === group.value)
  )
  const byId = computed(() => new Map(snapshot.value?.nodes.map((item) => [item.id, item])))
  const node = computed(() => byId.value.get(selected.value))
  const metrics = computed(() => {
    const summary = snapshot.value?.summary
    return [
      { label: '在线主机', value: summary ? `${summary.online} / ${summary.hosts}` : '—' },
      { label: '入方向记录', value: summary?.inbound.toLocaleString() ?? '—' },
      { label: '出方向记录', value: summary?.outbound.toLocaleString() ?? '—' },
      { label: '拒绝记录', value: summary?.blocked.toLocaleString() ?? '—' }
    ]
  })
  const related = computed(() =>
    (snapshot.value?.links ?? [])
      .filter((link) => link.source === selected.value || link.target === selected.value)
      .slice(0, 7)
      .map((link) => {
        const inbound = link.target === selected.value
        const opposite = byId.value.get(inbound ? link.source : link.target)
        return {
          key: `${link.source}:${link.target}`,
          label: `${inbound ? '←' : '→'} ${opposite?.label ?? ''}`,
          records: link.records
        }
      })
  )

  function captureLabel(state?: string) {
    if (state === 'active') return '正常'
    if (state === 'disabled') return '未启用'
    if (state?.startsWith('unsupported')) return '不支持'
    return state ? '未上报' : '—'
  }

  function auditLabel(status?: string) {
    if (status === 'missing') return '请安装auditd'
    if (status === 'stopped') return '未启动'
    if (status === 'running') return '已启用'
    return status ? '未上报' : '—'
  }

  function endpoint(address: string, port: number) {
    return `${address.includes(':') ? '[' + address + ']' : address}:${port}`
  }

  function defaultSelection(nodes: TopologyNode[]) {
    const currentHost = nodes.find((item) => item.agentId === host.value)
    return currentHost?.id ?? nodes.find((item) => item.kind === 'host')?.id ?? ''
  }

  async function load() {
    request?.abort()
    const controller = new AbortController()
    request = controller
    loading.value = !snapshot.value
    try {
      const data = await getTopology(
        {
          minutes: minutes.value,
          projectGroupId: group.value >= 0 ? group.value : undefined,
          agentId: host.value || undefined,
          direction: direction.value || undefined
        },
        controller.signal
      )
      if (controller.signal.aborted) return
      snapshot.value = data
      if (!data.nodes.some((item) => item.id === selected.value)) {
        selected.value = defaultSelection(data.nodes)
      }
      failed.value = false
    } catch {
      if (!controller.signal.aborted) failed.value = true
    } finally {
      if (!controller.signal.aborted) loading.value = false
    }
  }

  watch(group, () => {
    if (!filteredHosts.value.some((item) => item.agentId === host.value)) host.value = ''
  })
  watch([group, host, direction, minutes], () => {
    selected.value = ''
    void load()
  })
  onMounted(() => {
    void load()
    timer = window.setInterval(() => void load(), 5000)
    void Promise.all([getProjectGroupList(), getHostList()])
      .then(([list, known]) => {
        groups.value = list.list
        hosts.value = known.list
      })
      .catch(() => undefined)
  })
  onUnmounted(() => {
    window.clearInterval(timer)
    request?.abort()
  })
</script>

<style scoped src="../policy.css"></style>
<style scoped>
  .topology-filters {
    align-items: center;
  }
  .topology-filters :deep(.el-select) {
    width: 126px;
  }
  .topology-metrics {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 14px;
  }
  .topology-grid {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(210px, 255px);
    gap: 16px;
  }
  .topology-card {
    min-width: 0;
    padding: 16px;
  }
  .topology-card-heading {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 8px;
    margin-bottom: 12px;
  }
  .topology-card-heading h2 {
    margin: 0;
    font-size: 16px;
    font-weight: 650;
    color: var(--art-gray-900);
  }
  .topology-card-heading span,
  .topology-caption {
    color: var(--art-gray-600);
    font-size: 13px;
  }
  .network-canvas {
    overflow: hidden;
    border: 1px solid var(--art-gray-200);
    border-radius: 12px;
    background-color: var(--art-gray-100);
    background-image: radial-gradient(var(--art-gray-300) 0.8px, transparent 0.8px);
    background-size: 18px 18px;
  }
  .network-empty {
    display: grid;
    min-height: 360px;
    place-content: center;
    justify-items: center;
    gap: 8px;
    color: var(--art-gray-600);
  }
  .network-empty a {
    color: var(--el-color-primary);
  }
  .topology-legend {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 16px;
    padding-top: 13px;
    color: var(--art-gray-700);
    font-size: 12px;
  }
  .topology-legend span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .topology-legend i {
    width: 9px;
    height: 9px;
    border-radius: 50%;
  }
  .legend-host {
    background: #6484f6;
  }
  .legend-local {
    background: #20aa98;
  }
  .legend-external {
    background: #d99446;
  }
  .legend-blocked {
    background: #dc625c;
  }
  .selected-node {
    display: grid;
    justify-items: start;
    gap: 9px;
    padding: 9px 0 14px;
    overflow-wrap: anywhere;
  }
  .selected-node strong {
    color: var(--art-gray-900);
    font-size: 18px;
  }
  .node-summary {
    display: grid;
    gap: 9px;
    margin: 0;
  }
  .node-summary > div,
  .node-edges > div {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 8px;
    font-size: 13px;
  }
  .node-summary dt {
    color: var(--art-gray-600);
    flex-shrink: 0;
  }
  .node-summary dd {
    margin: 0;
    overflow-wrap: anywhere;
    text-align: right;
  }
  .node-edges {
    display: grid;
    gap: 8px;
    margin-top: 16px;
    padding-top: 13px;
    border-top: 1px solid var(--art-gray-200);
  }
  .node-edges span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  @media (max-width: 960px) {
    .topology-grid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 600px) {
    .topology-metrics {
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 8px;
    }
  }
</style>
