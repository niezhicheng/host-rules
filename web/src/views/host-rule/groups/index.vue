<template>
  <section class="policy-page">
    <header class="policy-heading">
      <div>
        <h1>项目组</h1>
        <p
          >主机默认归属默认分组。创建项目组后可将主机调整至对应分组，用于筛选主机、连接记录和网络拓扑。</p
        >
      </div>
      <div class="policy-actions">
        <ElButton :loading="loading" @click="load">刷新</ElButton>
        <ElButton type="primary" @click="edit()">新建项目组</ElButton>
      </div>
    </header>
    <div class="art-card policy-panel">
      <ElTable v-loading="loading" :data="rows" row-key="ID" empty-text="暂无项目组">
        <ElTableColumn label="项目组名称" min-width="180" show-overflow-tooltip>
          <template #default="{ row }">
            {{ row.name }}
            <ElTag v-if="row.ID === 0" size="small" effect="plain" class="default-tag">默认</ElTag>
          </template>
        </ElTableColumn>
        <ElTableColumn label="主机数量" width="125">
          <template #default="{ row }">{{ hostCounts.get(row.ID) ?? 0 }}</template>
        </ElTableColumn>
        <ElTableColumn label="操作" width="240">
          <template #default="{ row }">
            <ElButton link type="primary" @click="openHosts(row.ID)">查看主机</ElButton>
            <template v-if="row.ID !== 0">
              <ElButton link type="primary" @click="edit(row)">重命名</ElButton>
              <ElButton link type="danger" :disabled="working" @click="remove(row)">删除</ElButton>
            </template>
          </template>
        </ElTableColumn>
      </ElTable>
    </div>
    <ElDialog
      v-model="dialog"
      :title="selectedId ? '重命名项目组' : '新建项目组'"
      width="min(440px, calc(100vw - 32px))"
      :close-on-click-modal="false"
    >
      <ElForm label-position="top" @submit.prevent="save">
        <ElFormItem label="项目组名称">
          <ElInput v-model.trim="name" aria-label="项目组名称" maxlength="80" />
        </ElFormItem>
      </ElForm>
      <template #footer>
        <ElButton :disabled="working" @click="dialog = false">取消</ElButton>
        <ElButton type="primary" :loading="working" :disabled="!name" @click="save">保存</ElButton>
      </template>
    </ElDialog>
  </section>
</template>

<script setup lang="ts">
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    deleteProjectGroup,
    getHostList,
    getProjectGroupList,
    saveProjectGroup,
    type Host,
    type ProjectGroup
  } from '@/api/host-rule'

  defineOptions({ name: 'ProjectGroupList' })
  const router = useRouter()
  const groups = ref<ProjectGroup[]>([])
  const rows = computed(() => [{ ID: 0, name: '默认分组' }, ...groups.value])
  const hosts = ref<Host[]>([])
  const loading = ref(false)
  const working = ref(false)
  const dialog = ref(false)
  const name = ref('')
  const selectedId = ref<number>()
  const hostCounts = computed(() => {
    const counts = new Map<number, number>()
    for (const host of hosts.value)
      counts.set(host.projectGroupId, (counts.get(host.projectGroupId) ?? 0) + 1)
    return counts
  })

  async function load() {
    if (loading.value) return
    loading.value = true
    try {
      const [groupList, hostList] = await Promise.all([getProjectGroupList(), getHostList()])
      groups.value = groupList.list
      hosts.value = hostList.list
    } catch {
      // The API client displays the error.
    } finally {
      loading.value = false
    }
  }

  function edit(group?: { ID: number; name: string }) {
    name.value = group?.name ?? ''
    selectedId.value = group?.ID
    dialog.value = true
  }

  function openHosts(groupId: number) {
    void router.push({ name: 'HostAgentList', query: { group: String(groupId) } })
  }

  async function save() {
    if (working.value || !name.value) return
    working.value = true
    try {
      await saveProjectGroup(name.value, selectedId.value)
      dialog.value = false
      ElMessage.success('项目组已保存')
      await load()
    } catch {
      // Keep the name available for editing.
    } finally {
      working.value = false
    }
  }

  async function remove(group: { ID: number; name: string }) {
    if (working.value) return
    try {
      await ElMessageBox.confirm(`删除项目组「${group.name}」？`, '删除项目组', { type: 'warning' })
    } catch {
      return
    }
    working.value = true
    try {
      await deleteProjectGroup(group.ID)
      await load()
    } catch {
      // The API client displays the error.
    } finally {
      working.value = false
    }
  }

  onMounted(load)
</script>

<style scoped src="../policy.css"></style>
<style scoped>
  .default-tag {
    margin-left: 6px;
  }
</style>
