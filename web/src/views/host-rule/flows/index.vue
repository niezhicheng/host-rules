<template>
  <section :class="embedded ? 'detail-flows' : 'policy-page'">
    <header class="policy-heading">
      <div v-if="!embedded">
        <h1>连接记录</h1>
        <p>按项目组、主机和方向查询最近上报的连接记录。</p>
      </div>
      <div class="policy-actions">
        <ElTag :type="state === 'live' ? 'success' : state === 'unavailable' ? 'warning' : 'info'">
          {{ statusLabel[state] }}
        </ElTag>
        <ElButton @click="live = !live">{{ live ? '暂停更新' : '恢复更新' }}</ElButton>
      </div>
    </header>

    <div :class="embedded ? '' : 'art-card policy-panel'">
      <div class="flow-filters">
        <ElSelect v-if="!embedded" v-model="group" aria-label="项目组" placeholder="全部项目组">
          <ElOption label="全部项目组" :value="-1" />
          <ElOption label="默认分组" :value="0" />
          <ElOption v-for="item in groups" :key="item.ID" :value="item.ID" :label="item.name" />
        </ElSelect>
        <ElSelect
          v-if="!embedded"
          v-model="host"
          aria-label="主机"
          placeholder="全部主机"
          filterable
        >
          <ElOption label="全部主机" value="" />
          <ElOption
            v-for="item in visibleHosts"
            :key="item.ID"
            :value="item.agentId"
            :label="item.agentId"
          />
        </ElSelect>
        <ElSelect v-model="direction" aria-label="连接方向" placeholder="全部方向">
          <ElOption label="全部方向" value="" />
          <ElOption label="入方向" value="inbound" />
          <ElOption label="出方向" value="outbound" />
        </ElSelect>
      </div>
      <ElTable :data="records" row-key="ID" empty-text="暂无连接记录" max-height="650">
        <ElTableColumn label="时间" width="165">
          <template #default="{ row }">{{ new Date(row.time).toLocaleString() }}</template>
        </ElTableColumn>
        <ElTableColumn
          v-if="!embedded"
          prop="agentId"
          label="主机"
          min-width="115"
          show-overflow-tooltip
        />
        <ElTableColumn label="方向" width="96">
          <template #default="{ row }">
            <ElTag :type="row.direction === 'inbound' ? 'success' : 'primary'">
              {{ row.direction === 'inbound' ? '入方向' : '出方向' }}
            </ElTag>
          </template>
        </ElTableColumn>
        <ElTableColumn prop="protocol" label="协议" width="72" />
        <ElTableColumn label="本地地址" min-width="145" show-overflow-tooltip>
          <template #default="{ row }">{{ endpoint(row.localAddress, row.localPort) }}</template>
        </ElTableColumn>
        <ElTableColumn label="远端地址" min-width="145" show-overflow-tooltip>
          <template #default="{ row }">{{ endpoint(row.remoteAddress, row.remotePort) }}</template>
        </ElTableColumn>
        <ElTableColumn label="结果" width="95">
          <template #default="{ row }">
            <ElTag :type="row.outcome === 'blocked' ? 'danger' : 'success'">
              {{ outcomeLabel[row.outcome as HostFlow['outcome']] }}
            </ElTag>
          </template>
        </ElTableColumn>
        <ElTableColumn prop="application" label="进程" min-width="165" show-overflow-tooltip>
          <template #default="{ row }">{{ row.application || '—' }}</template>
        </ElTableColumn>
      </ElTable>
    </div>
  </section>
</template>

<script setup lang="ts">
  import { getHostList, getProjectGroupList, type Host, type ProjectGroup } from '@/api/host-rule'
  import { getFlowList, type FlowFilter, type HostFlow } from '@/api/host-flows'

  defineOptions({ name: 'HostFlowList' })
  const props = defineProps<{ agentId?: string }>()
  const embedded = computed(() => !!props.agentId)
  const records = ref<HostFlow[]>([])
  const groups = ref<ProjectGroup[]>([])
  const hosts = ref<Host[]>([])
  const group = ref(-1)
  const host = ref(props.agentId ?? '')
  const direction = ref<'' | HostFlow['direction']>('')
  const live = ref(true)
  const state = ref<'live' | 'connecting' | 'unavailable' | 'paused'>('connecting')
  const statusLabel = {
    live: '实时更新',
    connecting: '正在连接',
    unavailable: '连接中断，正在重试',
    paused: '已暂停'
  }
  const outcomeLabel = { established: '已建立', allowed: '允许', blocked: '拒绝' }
  const visibleHosts = computed(() =>
    group.value < 0
      ? hosts.value
      : hosts.value.filter((item) => item.projectGroupId === group.value)
  )

  function endpoint(ip: string, port: number) {
    return `${ip.includes(':') ? '[' + ip + ']' : ip}:${port}`
  }

  async function follow(filter: FlowFilter, signal: AbortSignal) {
    let cursor = 0
    let wait = false
    while (!signal.aborted) {
      try {
        const page = await getFlowList(filter, cursor, wait, signal)
        if (signal.aborted) return
        cursor = page.cursor
        wait = true
        if (page.reset) records.value = []
        if (page.list.length > 0) {
          records.value = [...page.list.reverse(), ...records.value].slice(0, 400)
        }
        state.value = 'live'
      } catch {
        if (signal.aborted) return
        state.value = 'unavailable'
        await new Promise((resolve) => window.setTimeout(resolve, 2000))
      }
    }
  }

  watch(group, () => {
    if (!embedded.value && !visibleHosts.value.some((item) => item.agentId === host.value))
      host.value = ''
  })
  watch(
    () => props.agentId,
    (agentId) => {
      if (agentId) host.value = agentId
    }
  )
  watch(
    [group, host, direction, live],
    ([groupId, agentId, flowDirection, enabled], previous, cleanup) => {
      if (!enabled) {
        state.value = 'paused'
        return
      }
      if (
        !previous ||
        groupId !== previous[0] ||
        agentId !== previous[1] ||
        flowDirection !== previous[2] ||
        !previous[3]
      ) {
        records.value = []
      }
      state.value = 'connecting'
      const controller = new AbortController()
      cleanup(() => controller.abort())
      void follow(
        {
          projectGroupId: groupId >= 0 ? groupId : undefined,
          agentId: agentId || undefined,
          direction: flowDirection || undefined
        },
        controller.signal
      )
    },
    { immediate: true }
  )

  onMounted(async () => {
    if (embedded.value) return
    try {
      const [projectGroups, projectHosts] = await Promise.all([
        getProjectGroupList(),
        getHostList()
      ])
      groups.value = projectGroups.list
      hosts.value = projectHosts.list
    } catch {
      // The API client displays inventory errors.
    }
  })
</script>

<style scoped src="../policy.css"></style>
<style scoped>
  .detail-flows {
    display: grid;
    gap: 10px;
  }

  .detail-flows .policy-heading {
    justify-content: flex-end;
  }

  .flow-filters {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    padding: 6px 0 12px;
  }

  .flow-filters :deep(.el-select) {
    width: min(170px, 100%);
  }
</style>
