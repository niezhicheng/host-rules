<template>
  <div class="detail-section">
    <div class="detail-toolbar">
      <p>关联主机将执行该安全组规则。若主机同时配置了主机规则，则优先匹配主机规则。</p>
      <div class="policy-actions">
        <ElButton type="primary" :disabled="!candidates.length" @click="openAdd">添加主机</ElButton>
      </div>
    </div>
    <ElTable :data="members" row-key="ID" empty-text="暂无关联主机">
      <ElTableColumn label="主机" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <RouterLink :to="{ name: 'HostDetail', query: { id: row.ID } }">
            {{ row.hostname || row.agentId }}
          </RouterLink>
          <div class="detail-note">{{ row.agentId }}</div>
        </template>
      </ElTableColumn>
      <ElTableColumn label="平台" width="100">
        <template #default="{ row }">{{
          row.platform === 'windows' ? 'Windows' : 'Linux'
        }}</template>
      </ElTableColumn>
      <ElTableColumn label="已引用安全组" width="130">
        <template #default="{ row }"
          >{{ row.securityGroupIds.length }} / {{ maxGroupsPerHost }}</template
        >
      </ElTableColumn>
      <ElTableColumn label="操作" width="100">
        <template #default="{ row }">
          <ElButton link type="danger" :disabled="working" @click="remove(row)">移出</ElButton>
        </template>
      </ElTableColumn>
    </ElTable>

    <ElDialog
      v-model="dialog"
      title="添加主机"
      width="min(520px, calc(100vw - 32px))"
      :close-on-click-modal="false"
    >
      <ElSelect v-model="selected" multiple filterable placeholder="选择主机" style="width: 100%">
        <ElOption
          v-for="host in candidates"
          :key="host.ID"
          :label="host.hostname ? `${host.hostname}（${host.agentId}）` : host.agentId"
          :value="host.ID"
          :disabled="host.securityGroupIds.length >= maxGroupsPerHost"
        />
      </ElSelect>
      <p class="detail-note">已引用 {{ maxGroupsPerHost }} 个安全组的主机不可再添加。</p>
      <template #footer>
        <ElButton :disabled="working" @click="dialog = false">取消</ElButton>
        <ElButton type="primary" :loading="working" :disabled="!selected.length" @click="add">
          添加
        </ElButton>
      </template>
    </ElDialog>
  </div>
</template>

<script setup lang="ts">
  import { ElMessage, ElMessageBox } from 'element-plus'
  import type { Host } from '@/api/host-rule'
  import { maxGroupsPerHost, setHostSecurityGroups } from '@/api/security-group'

  const props = defineProps<{ groupId: number; hosts: Host[] }>()
  const emit = defineEmits<{ changed: [] }>()

  const dialog = ref(false)
  const working = ref(false)
  const selected = ref<number[]>([])
  const members = computed(() =>
    props.hosts.filter((host) => host.securityGroupIds.includes(props.groupId))
  )
  const candidates = computed(() =>
    props.hosts.filter((host) => !host.securityGroupIds.includes(props.groupId))
  )

  function openAdd() {
    selected.value = []
    dialog.value = true
  }

  async function add() {
    if (working.value) return
    working.value = true
    let added = 0
    try {
      for (const id of selected.value) {
        const host = props.hosts.find((item) => item.ID === id)
        if (!host) continue
        await setHostSecurityGroups(id, [...host.securityGroupIds, props.groupId])
        added++
      }
      dialog.value = false
      ElMessage.success(`已添加 ${added} 台主机`)
    } catch {
      // The API client displays the error; hosts added before it stay added.
    } finally {
      working.value = false
      if (added) emit('changed')
    }
  }

  async function remove(host: Host) {
    if (working.value) return
    const remaining = host.securityGroupIds.filter((id) => id !== props.groupId)
    const warning = remaining.length
      ? '移出后立即生效。'
      : '该主机将移出最后一个安全组。若同时未配置主机规则，访问控制将关闭；若已配置主机规则，则仅执行主机规则。'
    try {
      await ElMessageBox.confirm(
        `将「${host.hostname || host.agentId}」移出安全组？${warning}`,
        '移出主机',
        {
          type: 'warning'
        }
      )
    } catch {
      return
    }
    working.value = true
    try {
      await setHostSecurityGroups(host.ID, remaining)
      ElMessage.success('主机已移出')
      emit('changed')
    } catch {
      // The API client displays the error.
    } finally {
      working.value = false
    }
  }
</script>

<style scoped src="../../policy.css"></style>
<style scoped src="../../host-detail/detail.css"></style>
