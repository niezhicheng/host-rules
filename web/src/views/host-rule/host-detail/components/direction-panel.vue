<template>
  <div class="detail-section">
    <ElAlert
      v-if="!filtering"
      type="info"
      :closable="false"
      title="该主机尚未配置主机规则，也未引用安全组，访问控制未启用。添加规则或应用安全组后，入方向默认拒绝，出方向默认允许。"
    />
    <ElAlert
      v-else-if="direction === 'ingress' && remotePort && !remoteAllowed"
      type="warning"
      :closable="false"
      :title="`入方向未允许 TCP ${remotePort}，规则生效后可能无法远程登录该主机。`"
    />

    <RuleTable
      :owner="{ kind: 'host', id: host.ID }"
      :direction="direction"
      :rules="hostRules"
      @changed="changed"
    >
      <template #actions>
        <ElButton :disabled="!groups.length" @click="openEdit">应用</ElButton>
      </template>
    </RuleTable>
    <p class="detail-note">
      每台主机最多
      {{ maxRulesPerHost }} 条主机规则。主机规则优先于安全组规则匹配，合并后每个方向最多 256 条。
    </p>

    <ElDialog
      v-model="dialog"
      title="引用安全组"
      width="min(560px, calc(100vw - 32px))"
      :close-on-click-modal="false"
    >
      <ElSelect
        v-model="selected"
        multiple
        filterable
        :multiple-limit="maxGroupsPerHost"
        placeholder="选择要引用的安全组"
        style="width: 100%"
      >
        <ElOption v-for="group in groups" :key="group.ID" :label="group.name" :value="group.ID" />
      </ElSelect>
      <p class="detail-note">
        最多引用
        {{ maxGroupsPerHost }}
        个安全组。引用后立即应用该安全组规则。未引用安全组且没有主机规则时，该主机不启用访问控制。
      </p>
      <ElTable
        v-if="selectedGroups.length"
        :data="selectedGroups"
        row-key="ID"
        class="dialog-groups"
      >
        <ElTableColumn label="安全组名称" min-width="160" show-overflow-tooltip>
          <template #default="{ row }">
            <ElButton link type="primary" @click="openGroup(row.ID)">{{ row.name }}</ElButton>
          </template>
        </ElTableColumn>
        <ElTableColumn :label="direction === 'ingress' ? '入方向规则' : '出方向规则'" width="120">
          <template #default="{ row }">{{
            direction === 'ingress' ? row.ingressRules : row.egressRules
          }}</template>
        </ElTableColumn>
        <ElTableColumn label="操作" width="110">
          <template #default="{ row }">
            <ElButton link type="primary" @click="openGroup(row.ID)">查看规则</ElButton>
          </template>
        </ElTableColumn>
      </ElTable>
      <template #footer>
        <ElButton :disabled="saving" @click="dialog = false">取消</ElButton>
        <ElButton type="primary" :loading="saving" @click="save">保存</ElButton>
      </template>
    </ElDialog>
  </div>
</template>

<script setup lang="ts">
  import { ElMessage } from 'element-plus'
  import type { Host } from '@/api/host-rule'
  import {
    getEffectiveRules,
    getHostRuleList,
    getSecurityGroupList,
    maxGroupsPerHost,
    maxRulesPerHost,
    setHostSecurityGroups,
    type EffectiveRule,
    type HostRule,
    type RuleDirection,
    type SecurityGroupSummary
  } from '@/api/security-group'
  import RuleTable from '../../security-group-detail/components/rule-table.vue'

  const props = defineProps<{ host: Host; direction: RuleDirection }>()
  const emit = defineEmits<{ changed: [] }>()
  const router = useRouter()

  const groups = ref<SecurityGroupSummary[]>([])
  const hostRuleList = ref<HostRule[]>([])
  const rules = ref<EffectiveRule[]>([])
  const filtering = ref(true)
  const loading = ref(false)
  const saving = ref(false)
  const dialog = ref(false)
  const selected = ref<number[]>([])
  let refreshRequested = false
  const hostRules = computed(() =>
    hostRuleList.value.filter((rule) => rule.direction === props.direction)
  )
  const selectedGroups = computed(() => {
    const selectedIds = new Set(selected.value)
    return groups.value.filter((group) => selectedIds.has(group.ID))
  })
  const remotePort = computed(() =>
    props.host.platform === 'windows' ? 3389 : props.host.platform === 'linux' ? 22 : 0
  )
  // Rules arrive in evaluation order; the first one covering the port decides.
  const remoteAllowed = computed(() => {
    const port = remotePort.value
    const first = rules.value.find(
      (rule) =>
        rule.direction === 'ingress' &&
        (rule.protocol === 'all' ||
          (rule.protocol === 'tcp' && rule.portFrom <= port && port <= rule.portTo))
    )
    return first?.action === 'allow'
  })

  async function load() {
    if (loading.value) {
      refreshRequested = true
      return
    }
    loading.value = true
    try {
      const [groupList, hostRulesResult, effective] = await Promise.all([
        getSecurityGroupList(),
        getHostRuleList(props.host.ID),
        getEffectiveRules(props.host.ID)
      ])
      groups.value = groupList.list
      hostRuleList.value = hostRulesResult.list
      rules.value = effective.rules
      filtering.value = effective.filtering
    } catch {
      // The API client displays the error.
    } finally {
      loading.value = false
      if (refreshRequested) {
        refreshRequested = false
        void load()
      }
    }
  }

  function changed() {
    void load()
    emit('changed')
  }

  function openGroup(id: number) {
    dialog.value = false
    void router.push({ name: 'SecurityGroupDetail', query: { id: String(id) } })
  }

  function openEdit() {
    selected.value = [...props.host.securityGroupIds]
    dialog.value = true
  }

  async function save() {
    if (saving.value) return
    saving.value = true
    try {
      await setHostSecurityGroups(props.host.ID, selected.value)
      dialog.value = false
      ElMessage.success(selected.value.length ? '安全组已应用' : '已取消全部安全组引用')
      emit('changed')
    } catch {
      // Keep the selection for correction.
    } finally {
      saving.value = false
    }
  }

  watch(
    () => [
      props.host.ID,
      props.host.securityGroupIds.join(','),
      props.host.lastSeen,
      props.direction
    ],
    load,
    { immediate: true }
  )
</script>

<style scoped src="../../policy.css"></style>
<style scoped src="../detail.css"></style>
<style scoped>
  .dialog-groups {
    margin-top: 12px;
  }
</style>
