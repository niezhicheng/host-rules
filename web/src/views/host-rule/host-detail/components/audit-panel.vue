<template>
  <div class="detail-section">
    <ElAlert
      v-if="host.platform && host.platform !== 'linux'"
      type="info"
      :closable="false"
      title="安全审计事件由 Linux auditd 上报，当前主机的操作系统不采集这些事件。"
    />
    <ElAlert
      v-else-if="host.auditStatus === 'missing'"
      type="warning"
      :closable="false"
      title="请安装auditd"
    />
    <ElAlert
      v-else-if="!host.auditStatus"
      type="info"
      :closable="false"
      title="等待主机上报安全审计事件。"
    />
    <template v-else>
      <div class="audit-metrics" aria-label="安全审计状态">
        <div>
          <span>状态</span>
          <strong>{{ statusLabel }}</strong>
        </div>
        <div>
          <span>审计开关</span>
          <strong>{{ enabledLabel }}</strong>
        </div>
        <div>
          <span>失败模式</span>
          <strong>{{ failureLabel }}</strong>
        </div>
        <div>
          <span>缓冲区</span>
          <strong>{{ host.audit?.backlogLimit || '—' }}</strong>
        </div>
        <div>
          <span>丢失事件</span>
          <strong>{{ host.audit?.lost || '—' }}</strong>
        </div>
      </div>
      <p class="detail-note">
        {{ ruleNote }}
      </p>
      <div class="audit-categories" aria-label="审计事件分类">
        <button
          v-for="item in categoryCards"
          :key="item.id"
          type="button"
          class="audit-category"
          :class="{ active: category === item.id }"
          @click="selectCategory(item.id)"
        >
          <span>{{ item.name }}</span>
          <strong>{{ item.count }}</strong>
        </button>
      </div>
      <p class="detail-note">{{ categoryNote }}</p>
      <div v-if="category !== 'all'" class="audit-types" aria-label="这一类的审计事件类型">
        <button
          v-for="item in typeCards"
          :key="item.type"
          type="button"
          class="audit-type"
          :class="{ active: eventType === item.type }"
          @click="eventType = eventType === item.type ? '' : item.type"
        >
          {{ typeLabel(item.type) }} · {{ item.count }}
        </button>
      </div>
      <ElTable
        :data="visibleEvents"
        row-key="ID"
        :empty-text="events.length ? '这一类最近没有事件' : '正在读取最近的审计事件'"
        max-height="520"
      >
        <ElTableColumn label="时间" width="170">
          <template #default="{ row }">{{ new Date(row.time).toLocaleString() }}</template>
        </ElTableColumn>
        <ElTableColumn label="分类" width="110">
          <template #default="{ row }">{{ categoryName(row.type) }}</template>
        </ElTableColumn>
        <ElTableColumn label="类型" min-width="150" show-overflow-tooltip>
          <template #default="{ row }">{{ typeLabel(row.type) }}</template>
        </ElTableColumn>
        <ElTableColumn label="结果" width="80">
          <template #default="{ row }">{{ resultLabel(row.result) }}</template>
        </ElTableColumn>
        <ElTableColumn label="账号" min-width="90" show-overflow-tooltip>
          <template #default="{ row }">{{ row.account || '—' }}</template>
        </ElTableColumn>
        <ElTableColumn label="来源" min-width="130" show-overflow-tooltip>
          <template #default="{ row }">{{ row.address || '—' }}</template>
        </ElTableColumn>
        <ElTableColumn label="程序" min-width="140" show-overflow-tooltip>
          <template #default="{ row }">{{ row.executable || '—' }}</template>
        </ElTableColumn>
        <ElTableColumn label="内容" min-width="260" show-overflow-tooltip>
          <template #default="{ row }">{{ row.summary || '—' }}</template>
        </ElTableColumn>
      </ElTable>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { getAuditEventList, type AuditEvent } from '@/api/host-audit'
  import type { Host } from '@/api/host-rule'

  const props = defineProps<{ host: Host }>()

  const events = ref<AuditEvent[]>([])
  const category = ref('all')
  const eventType = ref('')
  let cursor = 0
  let timer: number | undefined
  let request: AbortController | undefined

  type AuditCategory = {
    id: string
    name: string
    note: string
    types?: string[]
    prefixes?: string[]
  }

  const categories: AuditCategory[] = [
    {
      id: 'login',
      name: '登录认证',
      note: '登录、登出、认证、账号检查和会话开始或结束。',
      types: [
        'USER_LOGIN',
        'USER_LOGOUT',
        'USER_AUTH',
        'USER_ACCT',
        'USER_START',
        'USER_END',
        'LOGIN',
        'USER_CMD',
        'USER_TTY',
        'USER_ROLE_CHANGE',
        'USER_ERR'
      ]
    },
    {
      id: 'cred',
      name: '凭据',
      note: '获取、刷新、释放凭据，以及修改认证信息。',
      types: ['CRED_ACQ', 'CRED_REFR', 'CRED_DISP', 'USER_CHAUTHTOK']
    },
    {
      id: 'account',
      name: '账号管理',
      note: '用户、用户组和账号锁定等管理操作。',
      types: [
        'USER_MGMT',
        'GRP_MGMT',
        'ADD_USER',
        'DEL_USER',
        'ADD_GROUP',
        'DEL_GROUP',
        'ACCT_LOCK',
        'ACCT_UNLOCK'
      ]
    },
    {
      id: 'access',
      name: '访问控制',
      note: 'SELinux 或其他强制访问控制的允许和拒绝。',
      types: ['AVC', 'USER_AVC', 'SELINUX_ERR', 'USER_SELINUX_ERR', 'MAC_POLICY_LOAD', 'MAC_STATUS']
    },
    {
      id: 'syscall',
      name: '系统调用',
      note: '命中审计规则后记录的系统调用及其路径、命令和地址。',
      types: ['SYSCALL', 'PATH', 'CWD', 'EXECVE', 'SOCKADDR', 'FD_PAIR', 'BPRM_FCAPS', 'MMAP']
    },
    {
      id: 'network',
      name: '网络',
      note: '网络过滤配置、网卡混杂模式和 BPF 程序加载。',
      types: ['NETFILTER_CFG', 'ANOM_PROMISCUOUS', 'BPF', 'NETFILTER_PKT']
    },
    {
      id: 'crypto',
      name: '加密',
      note: '密钥操作、加密会话和加密失败。',
      types: ['CRYPTO_KEY_USER', 'CRYPTO_SESSION', 'CRYPTO_FAILURE_USER', 'CRYPTO_REPLAY_USER'],
      prefixes: ['CRYPTO_']
    },
    {
      id: 'service',
      name: '服务',
      note: '系统服务启动和停止。',
      types: ['SERVICE_START', 'SERVICE_STOP']
    },
    {
      id: 'audit',
      name: '审计服务',
      note: 'auditd 自身启动、停止、重新配置和日志轮转。',
      prefixes: ['DAEMON_'],
      types: [
        'DAEMON_START',
        'DAEMON_END',
        'DAEMON_ABORT',
        'DAEMON_CONFIG',
        'DAEMON_RECONFIG',
        'DAEMON_ROTATE',
        'DAEMON_RESUME',
        'CONFIG_CHANGE',
        'FEATURE_CHANGE',
        'TIME_ADJNTPVAL'
      ]
    },
    {
      id: 'anomaly',
      name: '异常',
      note: '程序异常退出、内存访问异常等异常事件。',
      types: ['ANOM_ABEND', 'ANOM_LOGIN_FAILURES', 'ANOM_ACCESS_FS', 'ANOM_EXEC', 'ANOM_MK_EXEC'],
      prefixes: ['ANOM_']
    },
    {
      id: 'integrity',
      name: '完整性',
      note: '文件完整性检查的规则、数据和结果。',
      types: ['INTEGRITY_DATA', 'INTEGRITY_METADATA', 'INTEGRITY_STATUS', 'INTEGRITY_HASH', 'INTEGRITY_RULE'],
      prefixes: ['INTEGRITY_']
    },
    {
      id: 'other',
      name: '其他',
      note: '尚未归入以上分类的审计事件。'
    }
  ]

  const statusLabel = computed(() => {
    if (props.host.auditStatus === 'running') return '已启用'
    if (props.host.auditStatus === 'stopped') return '未启动'
    return props.host.auditStatus || '—'
  })
  const enabledLabel = computed(() => {
    const value = props.host.audit?.enabled
    if (value === '0') return '关闭'
    if (value === '1') return '开启'
    if (value === '2') return '锁定'
    return value || '—'
  })
  const failureLabel = computed(() => {
    const value = props.host.audit?.failure
    if (value === '0') return '静默'
    if (value === '1') return '写入系统日志'
    if (value === '2') return '内核停止'
    return value || '—'
  })
  const ruleNote = computed(() => {
    const rules = props.host.audit?.rules ?? []
    if (!rules.length) return '当前没有自定义审计规则。登录、认证等事件仍会由系统审计记录。'
    return `当前加载了 ${rules.length} 条审计规则：${rules.join('；')}`
  })
  const categoryCards = computed(() => [
    { id: 'all', name: '全部', count: events.value.length },
    ...categories.map((item) => ({
      id: item.id,
      name: item.name,
      count: events.value.filter((event) => categoryOf(event.type) === item.id).length
    }))
  ])
  const visibleEvents = computed(() => {
    const scoped =
      category.value === 'all'
        ? events.value
        : events.value.filter((event) => categoryOf(event.type) === category.value)
    return eventType.value ? scoped.filter((event) => event.type === eventType.value) : scoped
  })
  const typeCards = computed(() => {
    const seen = new Map<string, number>()
    for (const event of events.value) {
      if (categoryOf(event.type) !== category.value) continue
      seen.set(event.type, (seen.get(event.type) ?? 0) + 1)
    }
    const selected = categories.find((item) => item.id === category.value)
    const known = selected?.types ?? []
    for (const type of known) {
      if (!seen.has(type)) seen.set(type, 0)
    }
    return [...seen.entries()]
      .sort((left, right) => right[1] - left[1] || left[0].localeCompare(right[0]))
      .map(([type, count]) => ({ type, count }))
  })
  const categoryNote = computed(() => {
    if (category.value === 'all') return '按 auditd 事件类型分类。点选分类后只显示这一类。'
    return categories.find((item) => item.id === category.value)?.note ?? ''
  })

  const typeNames: Record<string, string> = {
    USER_LOGIN: '登录',
    USER_LOGOUT: '登出',
    USER_AUTH: '认证',
    USER_ACCT: '账号检查',
    USER_START: '会话开始',
    USER_END: '会话结束',
    LOGIN: '登录会话',
    USER_CMD: '用户命令',
    USER_TTY: '终端输入',
    USER_ROLE_CHANGE: '角色变更',
    USER_ERR: '用户错误',
    CRED_ACQ: '获取凭据',
    CRED_REFR: '刷新凭据',
    CRED_DISP: '释放凭据',
    USER_CHAUTHTOK: '修改认证信息',
    USER_MGMT: '用户管理',
    GRP_MGMT: '用户组管理',
    ADD_USER: '添加用户',
    DEL_USER: '删除用户',
    ADD_GROUP: '添加用户组',
    DEL_GROUP: '删除用户组',
    SYSCALL: '系统调用',
    PATH: '文件路径',
    CWD: '当前目录',
    EXECVE: '执行命令',
    AVC: '访问控制',
    USER_AVC: '用户访问控制',
    NETFILTER_CFG: '网络过滤配置',
    ANOM_PROMISCUOUS: '网卡混杂模式',
    BPF: 'BPF 程序',
    CRYPTO_KEY_USER: '密钥操作',
    CRYPTO_SESSION: '加密会话',
    SERVICE_START: '服务启动',
    SERVICE_STOP: '服务停止',
    DAEMON_START: '审计服务启动',
    DAEMON_END: '审计服务停止',
    CONFIG_CHANGE: '审计配置变更',
    TIME_ADJNTPVAL: '时间调整',
    CRYPTO_FAILURE_USER: '加密失败'
  }

  function selectCategory(id: string) {
    category.value = id
    eventType.value = ''
  }
  function categoryOf(type: string) {
    for (const item of categories) {
      if (item.types?.includes(type)) return item.id
      if (item.prefixes?.some((prefix) => type.startsWith(prefix))) return item.id
    }
    return 'other'
  }
  function categoryName(type: string) {
    const id = categoryOf(type)
    return categories.find((item) => item.id === id)?.name ?? '其他'
  }
  function typeLabel(type: string) {
    return typeNames[type] ? `${typeNames[type]} · ${type}` : type
  }
  function resultLabel(result?: string) {
    if (result === 'success' || result === '1') return '成功'
    if (result === 'failed' || result === 'fail' || result === '0') return '失败'
    return result || '—'
  }

  async function load() {
    request?.abort()
    const controller = new AbortController()
    request = controller
    try {
      for (let pageIndex = 0; pageIndex < 8; pageIndex++) {
        const page = await getAuditEventList(props.host.agentId, cursor, controller.signal)
        if (controller.signal.aborted) return
        if (page.reset) {
          events.value = []
          cursor = 0
        }
        const previous = cursor
        cursor = page.cursor
        if (page.list.length) {
          events.value = [...page.list.slice().reverse(), ...events.value].slice(0, 800)
        }
        if (!page.list.length || cursor === previous) return
      }
    } catch {
      // The next poll retries. The host status above stays visible.
    }
  }

  watch(
    () => props.host.agentId,
    () => {
      events.value = []
      category.value = 'all'
      eventType.value = ''
      cursor = 0
      void load()
    },
    { immediate: true }
  )

  onMounted(() => {
    timer = window.setInterval(() => void load(), 3000)
  })
  onUnmounted(() => {
    window.clearInterval(timer)
    request?.abort()
  })
</script>

<style scoped>
  .audit-metrics {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 12px;
    margin-bottom: 12px;
  }

  .audit-metrics div {
    display: grid;
    gap: 6px;
  }

  .audit-metrics span,
  .audit-category span {
    color: var(--art-gray-600);
    font-size: 12px;
  }

  .audit-metrics strong {
    font-size: 16px;
    font-weight: 650;
  }

  .audit-categories {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 12px 0;
  }

  .audit-category {
    display: grid;
    gap: 4px;
    min-width: 92px;
    padding: 8px 10px;
    border: 1px solid var(--art-gray-300);
    border-radius: 8px;
    background: transparent;
    text-align: left;
    cursor: pointer;
  }

  .audit-category strong {
    font-size: 16px;
    font-weight: 650;
  }

  .audit-category.active {
    border-color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
  }

  .audit-types {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0 0 12px;
  }

  .audit-type {
    padding: 4px 8px;
    border: 1px solid var(--art-gray-300);
    border-radius: 999px;
    background: transparent;
    cursor: pointer;
  }

  .audit-type.active {
    border-color: var(--el-color-primary);
    color: var(--el-color-primary);
  }

  @media (max-width: 900px) {
    .audit-metrics {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
