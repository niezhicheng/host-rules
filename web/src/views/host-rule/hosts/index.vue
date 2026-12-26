<template>
  <section class="policy-page">
    <header class="policy-heading">
      <div>
        <h1>主机列表</h1>
        <p
          >查看主机在线状态。规则保存后立即生效，可进入主机详情按入方向、出方向配置主机规则、引用安全组和抗攻击防护。</p
        >
      </div>
      <div class="policy-actions">
        <ElSelect v-model="groupFilter" aria-label="筛选项目组" style="width: 170px">
          <ElOption label="全部项目组" :value="-1" />
          <ElOption label="默认分组" :value="0" />
          <ElOption v-for="group in groups" :key="group.ID" :label="group.name" :value="group.ID" />
        </ElSelect>
        <ElButton :loading="loading" @click="refresh">刷新</ElButton>
        <ElButton type="primary" @click="openEnrollment()">添加主机</ElButton>
      </div>
    </header>

    <div class="policy-metrics hosts-metrics" aria-label="主机统计">
      <div class="art-card policy-metric">
        <span>主机总数</span>
        <strong>{{ ready ? visibleHosts.length : '—' }}</strong>
      </div>
      <div class="art-card policy-metric">
        <span>在线主机</span>
        <strong>{{ ready ? onlineCount : '—' }}</strong>
      </div>
    </div>

    <div class="art-card policy-panel">
      <ElTable
        v-loading="loading"
        :data="visibleHosts"
        row-key="ID"
        empty-text="当前筛选条件下暂无主机"
      >
        <ElTableColumn label="主机标识" min-width="130" show-overflow-tooltip>
          <template #default="{ row }">
            <ElButton link type="primary" @click="openDetail(row)">{{ row.agentId }}</ElButton>
          </template>
        </ElTableColumn>
        <ElTableColumn prop="hostname" label="主机名" min-width="120" show-overflow-tooltip>
          <template #default="{ row }">{{ row.hostname || '—' }}</template>
        </ElTableColumn>
        <ElTableColumn label="项目组" min-width="120" show-overflow-tooltip>
          <template #default="{ row }">{{
            groupNames.get(row.projectGroupId) ?? '默认分组'
          }}</template>
        </ElTableColumn>
        <ElTableColumn label="安全组" min-width="140" show-overflow-tooltip>
          <template #default="{ row }">
            <template v-if="row.securityGroupIds.length">
              {{
                row.securityGroupIds
                  .map((id: number) => securityGroupNames.get(id) ?? `#${id}`)
                  .join('、')
              }}
            </template>
            <span v-else class="unfiltered">未引用</span>
          </template>
        </ElTableColumn>
        <ElTableColumn label="平台" width="105">
          <template #default="{ row }">{{ platformLabel(row.platform) }}</template>
        </ElTableColumn>
        <ElTableColumn label="在线状态" width="100">
          <template #default="{ row }">
            <ElTag :type="isOnline(row) ? 'success' : 'info'">
              {{ row.lastSeen ? (isOnline(row) ? '在线' : '离线') : '未连接' }}
            </ElTag>
          </template>
        </ElTableColumn>
        <ElTableColumn label="连接采集" min-width="138">
          <template #default="{ row }">
            <ElTooltip
              v-if="row.telemetryStatus && row.telemetryStatus !== 'active'"
              :content="row.telemetryStatus"
            >
              <span>{{ captureLabel(row.telemetryStatus) }}</span>
            </ElTooltip>
            <span v-else-if="row.telemetryStatus === 'active'">
              正常<span v-if="row.telemetryDropped"> · 丢弃 {{ row.telemetryDropped }} 条</span>
            </span>
            <span v-else>—</span>
          </template>
        </ElTableColumn>
        <ElTableColumn label="安全审计" min-width="150">
          <template #default="{ row }">{{ auditLabel(row) }}</template>
        </ElTableColumn>
        <ElTableColumn label="最近上报" min-width="170">
          <template #default="{ row }">{{ formatSeen(row.lastSeen) }}</template>
        </ElTableColumn>
        <ElTableColumn label="操作" min-width="150">
          <template #default="{ row }">
            <ElButton link type="primary" @click="openDetail(row)">详情</ElButton>
            <ElButton link type="primary" @click="openMove(row)">调整项目组</ElButton>
          </template>
        </ElTableColumn>
      </ElTable>
    </div>
    <HostEnrollment
      v-model="enrollmentOpen"
      :groups="groups"
      :default-group="Math.max(groupFilter, 0)"
      @changed="refreshAfterChange"
    />
    <ElDialog
      v-model="moveOpen"
      title="调整项目组"
      width="min(440px, calc(100vw - 32px))"
      :close-on-click-modal="false"
    >
      <ElForm label-position="top">
        <ElFormItem :label="movingHost?.agentId ?? '主机'">
          <ElSelect v-model="moveGroup">
            <ElOption label="默认分组" :value="0" />
            <ElOption
              v-for="group in groups"
              :key="group.ID"
              :label="group.name"
              :value="group.ID"
            />
          </ElSelect>
        </ElFormItem>
      </ElForm>
      <p>项目组仅用于归类和筛选，调整后不会改变该主机的访问控制规则。</p>
      <template #footer>
        <ElButton :disabled="moving" @click="moveOpen = false">取消</ElButton>
        <ElButton type="primary" :loading="moving" @click="saveMove">保存</ElButton>
      </template>
    </ElDialog>
  </section>
</template>

<script setup lang="ts">
  import { ElMessage } from 'element-plus'
  import {
    getHostList,
    getProjectGroupList,
    moveHost,
    type Host,
    type ProjectGroup
  } from '@/api/host-rule'
  import { getSecurityGroupList, type SecurityGroup } from '@/api/security-group'
  import HostEnrollment from './components/host-enrollment.vue'

  defineOptions({ name: 'HostAgentList' })

  const route = useRoute()
  const router = useRouter()
  const hosts = ref<Host[]>([])
  const groups = ref<ProjectGroup[]>([])
  const groupFilter = ref(-1)
  const enrollmentOpen = ref(false)
  const moveOpen = ref(false)
  const moving = ref(false)
  const movingHost = ref<Host>()
  const moveGroup = ref(0)
  const securityGroups = ref<SecurityGroup[]>([])
  const groupNames = computed(() => new Map(groups.value.map((group) => [group.ID, group.name])))
  const securityGroupNames = computed(
    () => new Map(securityGroups.value.map((group) => [group.ID, group.name]))
  )
  const visibleHosts = computed(() =>
    groupFilter.value === -1
      ? hosts.value
      : hosts.value.filter((host) => host.projectGroupId === groupFilter.value)
  )
  watch(
    () => route.query.group,
    (group) => {
      groupFilter.value =
        typeof group === 'string' && /^(0|[1-9][0-9]*)$/.test(group) ? Number(group) : -1
    },
    { immediate: true }
  )
  function captureLabel(status?: string) {
    if (status === 'disabled') return '未启用'
    if (status?.startsWith('unsupported')) return '不支持'
    return '未上报'
  }
  function auditLabel(host: Host) {
    const status = host.auditStatus
    if (status === 'missing') return '请安装auditd'
    if (status === 'stopped') return '未启动'
    if (status === 'running') {
      const count = host.audit?.rules?.length ?? 0
      return count ? `已启用 · ${count} 条规则` : '已启用 · 无规则'
    }
    return status ? '未上报' : '—'
  }

  const ready = ref(false)
  const loading = ref(false)
  const now = ref(Date.now())
  let pending = false
  let refreshRequested = false
  let timer: number | undefined

  const isOnline = (host: Host) =>
    host.lastSeen !== null && now.value - Date.parse(host.lastSeen) < 120_000
  const onlineCount = computed(() => visibleHosts.value.filter(isOnline).length)
  function platformLabel(platform: string) {
    if (platform === 'linux') return 'Linux'
    if (platform === 'windows') return 'Windows'
    if (platform === 'darwin') return 'macOS'
    return platform || '—'
  }

  function formatSeen(lastSeen: string | null) {
    return lastSeen ? new Date(lastSeen).toLocaleString() : '—'
  }

  async function load(silent = false) {
    if (pending) return
    pending = true
    loading.value = !silent
    now.value = Date.now()
    try {
      hosts.value = (await getHostList()).list
      ready.value = true
    } catch {
      // Keep the last successfully received report on screen.
    } finally {
      loading.value = false
      pending = false
      if (refreshRequested) {
        refreshRequested = false
        void load(true)
      }
    }
  }

  async function refresh() {
    try {
      const [list, securityGroupList] = await Promise.all([
        getProjectGroupList(),
        getSecurityGroupList(),
        load()
      ])
      groups.value = list.list
      securityGroups.value = securityGroupList.list
    } catch {
      // Errors are displayed by the API client.
    }
  }

  function refreshAfterChange() {
    if (pending) refreshRequested = true
    else void load(true)
  }

  function openEnrollment() {
    enrollmentOpen.value = true
  }

  function openDetail(host: Host) {
    void router.push({ name: 'HostDetail', query: { id: host.ID } })
  }

  function openMove(host: Host) {
    movingHost.value = host
    moveGroup.value = host.projectGroupId
    moveOpen.value = true
  }

  async function saveMove() {
    if (moving.value || !movingHost.value) return
    moving.value = true
    try {
      await moveHost(movingHost.value.ID, moveGroup.value)
      moveOpen.value = false
      refreshAfterChange()
      ElMessage.success('主机项目组已更新')
    } catch {
      // The selected group stays available for retry.
    } finally {
      moving.value = false
    }
  }

  onMounted(() => {
    void refresh()
    timer = window.setInterval(() => void load(true), 15_000)
  })
  onUnmounted(() => window.clearInterval(timer))
</script>

<style scoped src="../policy.css"></style>
<style scoped>
  .hosts-metrics {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .unfiltered {
    color: var(--art-gray-500);
  }
</style>
