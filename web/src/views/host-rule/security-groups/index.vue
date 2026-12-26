<template>
  <section class="policy-page">
    <header class="policy-heading">
      <div>
        <h1>安全组</h1>
        <p>
          安全组是有状态的虚拟防火墙：入方向默认拒绝、出方向默认允许，已建立连接的回包自动允许。
          一台主机最多引用 {{ maxGroupsPerHost }} 个安全组。主机规则优先于安全组规则匹配。
        </p>
      </div>
      <div class="policy-actions">
        <ElButton :loading="loading" @click="load">刷新</ElButton>
        <ElButton type="primary" @click="edit()">创建安全组</ElButton>
      </div>
    </header>
    <div class="art-card policy-panel">
      <ElTable v-loading="loading" :data="groups" row-key="ID" empty-text="暂无安全组">
        <ElTableColumn label="安全组名称" min-width="180" show-overflow-tooltip>
          <template #default="{ row }">
            <ElButton link type="primary" @click="open(row)">{{ row.name }}</ElButton>
            <ElTag v-if="row.isDefault" size="small" effect="plain" class="default-tag">默认</ElTag>
          </template>
        </ElTableColumn>
        <ElTableColumn prop="description" label="描述" min-width="220" show-overflow-tooltip>
          <template #default="{ row }">{{ row.description || '—' }}</template>
        </ElTableColumn>
        <ElTableColumn label="入方向规则" width="110" prop="ingressRules" />
        <ElTableColumn label="出方向规则" width="110" prop="egressRules" />
        <ElTableColumn label="关联主机" width="100" prop="hosts" />
        <ElTableColumn label="操作" width="200">
          <template #default="{ row }">
            <ElButton link type="primary" @click="open(row)">配置规则</ElButton>
            <ElButton link type="primary" @click="edit(row)">编辑</ElButton>
            <ElTooltip
              :disabled="!deleteBlocked(row)"
              :content="row.isDefault ? '默认安全组不能删除' : '请先移出关联主机'"
            >
              <span>
                <ElButton
                  link
                  type="danger"
                  :disabled="working || deleteBlocked(row)"
                  @click="remove(row)"
                  >删除</ElButton
                >
              </span>
            </ElTooltip>
          </template>
        </ElTableColumn>
      </ElTable>
    </div>
    <ElDialog
      v-model="dialog"
      :title="selectedId ? '编辑安全组' : '创建安全组'"
      width="min(480px, calc(100vw - 32px))"
      :close-on-click-modal="false"
    >
      <ElForm label-position="top" @submit.prevent="save">
        <ElFormItem label="安全组名称" required>
          <ElInput v-model.trim="form.name" maxlength="64" show-word-limit />
        </ElFormItem>
        <ElFormItem label="描述">
          <ElInput
            v-model.trim="form.description"
            type="textarea"
            :rows="3"
            maxlength="256"
            show-word-limit
          />
        </ElFormItem>
      </ElForm>
      <template #footer>
        <ElButton :disabled="working" @click="dialog = false">取消</ElButton>
        <ElButton type="primary" :loading="working" :disabled="!form.name" @click="save"
          >保存</ElButton
        >
      </template>
    </ElDialog>
  </section>
</template>

<script setup lang="ts">
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    deleteSecurityGroup,
    getSecurityGroupList,
    maxGroupsPerHost,
    saveSecurityGroup,
    type SecurityGroupSummary
  } from '@/api/security-group'

  defineOptions({ name: 'SecurityGroupList' })
  const router = useRouter()
  const groups = ref<SecurityGroupSummary[]>([])
  const loading = ref(false)
  const working = ref(false)
  const dialog = ref(false)
  const selectedId = ref<number>()
  const form = ref({ name: '', description: '' })

  const deleteBlocked = (group: SecurityGroupSummary) => group.isDefault || group.hosts > 0

  async function load() {
    if (loading.value) return
    loading.value = true
    try {
      groups.value = (await getSecurityGroupList()).list
    } catch {
      // The API client displays the error.
    } finally {
      loading.value = false
    }
  }

  function open(group: SecurityGroupSummary) {
    void router.push({ name: 'SecurityGroupDetail', query: { id: String(group.ID) } })
  }

  function edit(group?: SecurityGroupSummary) {
    form.value = { name: group?.name ?? '', description: group?.description ?? '' }
    selectedId.value = group?.ID
    dialog.value = true
  }

  async function save() {
    if (working.value || !form.value.name) return
    working.value = true
    try {
      const group = await saveSecurityGroup(form.value, selectedId.value)
      dialog.value = false
      ElMessage.success('安全组已保存')
      if (!selectedId.value) {
        void router.push({ name: 'SecurityGroupDetail', query: { id: String(group.ID) } })
        return
      }
      await load()
    } catch {
      // Keep the form available for correction.
    } finally {
      working.value = false
    }
  }

  async function remove(group: SecurityGroupSummary) {
    if (working.value) return
    try {
      await ElMessageBox.confirm(
        `删除安全组「${group.name}」及其全部规则？此操作不可撤销。`,
        '删除安全组',
        { type: 'warning' }
      )
    } catch {
      return
    }
    working.value = true
    try {
      await deleteSecurityGroup(group.ID)
      ElMessage.success('安全组已删除')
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
