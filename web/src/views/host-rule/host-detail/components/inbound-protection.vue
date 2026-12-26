<template>
  <div class="detail-section">
    <div class="detail-toolbar">
      <p>
        防御 SYN、UDP、ICMP 洪水攻击和端口扫描。基于 Linux XDP
        在网卡驱动层按来源和网卡总量限速，并先于访问控制规则生效。阈值填写 0
        表示关闭对应限速，修改后自动保存并下发。
      </p>
      <div class="policy-actions">
        <ElButton :loading="loading" @click="load">刷新</ElButton>
      </div>
    </div>
    <ElAlert
      v-if="host.platform && host.platform !== 'linux'"
      type="info"
      :closable="false"
      title="抗攻击防护基于 Linux XDP，当前主机的操作系统不支持。"
    />
    <template v-else-if="config">
      <ElForm label-position="top" @submit.prevent>
        <ElFormItem label="启用抗攻击防护">
          <ElSwitch v-model="config.enabled" :before-change="confirmEnable" />
        </ElFormItem>
        <div class="protection-controls">
          <ElFormItem v-for="limit in limits" :key="limit.key" :label="limit.label">
            <ElInputNumber v-model="config[limit.key]" :min="0" :max="limit.max" :precision="0" />
          </ElFormItem>
        </div>
      </ElForm>
      <p class="detail-note">
        {{ saveStatus }}防护状态：{{ protectionLabel(host.protection?.status)
        }}<template v-if="host.protection?.interface"
          >，网卡 {{ host.protection.interface }}</template
        >。需要配置入方向网卡后生效。
      </p>
      <div class="protection-counters" aria-label="丢弃计数">
        <div v-for="counter in counters" :key="counter.key" class="protection-counter">
          <span>{{ counter.label }}</span>
          <strong>{{ host.protection?.[counter.key] ?? '—' }}</strong>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { ElMessageBox } from 'element-plus'
  import type { Host } from '@/api/host-rule'
  import { getProtection, saveProtection, type IngressProtection } from '@/api/ingress-protection'

  const props = defineProps<{ host: Host }>()
  const emit = defineEmits<{ changed: [] }>()

  const config = ref<IngressProtection>()
  const loading = ref(false)
  const saving = ref(false)
  const failed = ref(false)
  const saveStatus = computed(() =>
    saving.value ? '正在保存…' : failed.value ? '保存失败，请修正后重试。' : ''
  )
  let saveTimer: number | undefined
  let saved = ''
  const limits = [
    { key: 'synSource', label: '每来源 TCP SYN / 秒', max: 1_000_000 },
    { key: 'synTotal', label: '总 TCP 新建连接 / 秒', max: 1_000_000 },
    { key: 'udpSource', label: '每来源 UDP 包 / 秒', max: 1_000_000 },
    { key: 'udpTotal', label: '总 UDP 包 / 秒', max: 1_000_000 },
    { key: 'icmpSource', label: '每来源 ICMP Echo 包 / 秒', max: 1_000_000 },
    { key: 'icmpTotal', label: '总 ICMP Echo 包 / 秒', max: 1_000_000 },
    { key: 'scanTargets', label: '每来源不同 TCP 目标 / 秒', max: 512 }
  ] as const
  const counters = [
    { key: 'syn', label: 'SYN 丢弃' },
    { key: 'udp', label: 'UDP 丢弃' },
    { key: 'icmp', label: 'ICMP 丢弃' },
    { key: 'scan', label: '扫描丢弃' },
    { key: 'connection', label: '总连接限速丢弃' }
  ] as const

  function protectionLabel(status?: string) {
    const known: Record<string, string> = {
      active: '已启用',
      disabled: '未启用',
      preview: '未生效',
      'configure a Linux ingress interface': '未配置网卡'
    }
    return !status ? '等待主机上报' : known[status] || status
  }

  async function load() {
    if (loading.value) return
    loading.value = true
    try {
      const settings = await getProtection(props.host.ID)
      window.clearTimeout(saveTimer)
      saved = JSON.stringify(settings.config)
      failed.value = false
      config.value = settings.config
    } catch {
      // Preserve the current form on network errors.
    } finally {
      loading.value = false
    }
  }

  async function confirmEnable() {
    if (config.value?.enabled) return true
    try {
      await ElMessageBox.confirm(
        '启用后，该主机将立即按阈值丢弃超限报文。确认启用？',
        '启用抗攻击防护',
        { type: 'warning' }
      )
      return true
    } catch {
      return false
    }
  }

  async function save() {
    if (!config.value || saving.value) return
    const input = { ...config.value }
    const snapshot = JSON.stringify(input)
    if (snapshot === saved) return
    if (limits.some(({ key }) => !Number.isInteger(input[key]))) {
      failed.value = true
      return
    }
    saving.value = true
    try {
      await saveProtection(props.host.ID, input)
      saved = snapshot
      failed.value = false
      emit('changed')
    } catch {
      failed.value = true
    } finally {
      saving.value = false
    }
    if (!failed.value) scheduleSave()
  }

  function scheduleSave() {
    window.clearTimeout(saveTimer)
    saveTimer = window.setTimeout(() => void save(), 600)
  }

  watch(config, scheduleSave, { deep: true })
  watch(() => props.host.ID, load, { immediate: true })
  onUnmounted(() => {
    window.clearTimeout(saveTimer)
    void save()
  })
</script>

<style scoped src="../../policy.css"></style>
<style scoped src="../detail.css"></style>
<style scoped>
  .protection-controls {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
    gap: 0 14px;
  }

  .protection-controls :deep(.el-input-number) {
    width: 100%;
  }

  .protection-counters {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
    gap: 10px;
  }

  .protection-counter {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 10px 14px;
    border: 1px solid var(--art-gray-200);
    border-radius: 8px;
  }

  .protection-counter span {
    color: var(--art-gray-600);
    font-size: 12px;
  }

  .protection-counter strong {
    font-size: 18px;
    font-variant-numeric: tabular-nums;
  }
</style>
