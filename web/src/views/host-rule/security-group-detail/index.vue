<template>
  <section class="policy-page">
    <header class="policy-heading">
      <div>
        <ElButton link @click="router.push({ name: 'SecurityGroupList' })">← 返回安全组</ElButton>
        <h1>
          {{ group?.name || '安全组' }}
          <ElTag v-if="group?.isDefault" size="small" effect="plain">默认</ElTag>
        </h1>
        <p>{{ group?.description || '规则按优先级从 1 到 100 依次匹配，命中即停止。' }}</p>
      </div>
      <div class="policy-actions">
        <ElButton :loading="loading" @click="load">刷新</ElButton>
      </div>
    </header>

    <ElAlert v-if="missing" type="warning" :closable="false" title="安全组不存在，可能已被删除。" />
    <div v-else-if="group" class="art-card policy-panel">
      <ElTabs v-model="tab">
        <ElTabPane :label="`入方向（${ingress.length}）`" name="ingress">
          <RuleTable
            :owner="{ kind: 'group', id: group.ID }"
            direction="ingress"
            :rules="ingress"
            @changed="load"
          />
        </ElTabPane>
        <ElTabPane :label="`出方向（${egress.length}）`" name="egress">
          <RuleTable
            :owner="{ kind: 'group', id: group.ID }"
            direction="egress"
            :rules="egress"
            @changed="load"
          />
        </ElTabPane>
        <ElTabPane :label="`关联主机（${group.hosts}）`" name="hosts">
          <GroupHosts :group-id="group.ID" :hosts="hosts" @changed="load" />
        </ElTabPane>
      </ElTabs>
    </div>
  </section>
</template>

<script setup lang="ts">
  import { getHostList, type Host } from '@/api/host-rule'
  import {
    getSecurityGroupList,
    getSecurityRuleList,
    type SecurityGroupSummary,
    type SecurityRule
  } from '@/api/security-group'
  import GroupHosts from './components/group-hosts.vue'
  import RuleTable from './components/rule-table.vue'

  defineOptions({ name: 'SecurityGroupDetail' })

  const route = useRoute()
  const router = useRouter()
  const groupId = computed(() => Number(route.query.id) || 0)
  const tab = ref<'ingress' | 'egress' | 'hosts'>('ingress')
  const group = ref<SecurityGroupSummary>()
  const rules = ref<SecurityRule[]>([])
  const hosts = ref<Host[]>([])
  const loading = ref(false)
  const missing = ref(false)
  const ingress = computed(() => rules.value.filter((rule) => rule.direction === 'ingress'))
  const egress = computed(() => rules.value.filter((rule) => rule.direction === 'egress'))

  async function load() {
    if (loading.value || !groupId.value) return
    loading.value = true
    try {
      const [groups, hostList] = await Promise.all([getSecurityGroupList(), getHostList()])
      group.value = groups.list.find((item) => item.ID === groupId.value)
      missing.value = !group.value
      hosts.value = hostList.list
      rules.value = group.value ? (await getSecurityRuleList(groupId.value)).list : []
    } catch {
      // The API client displays the error.
    } finally {
      loading.value = false
    }
  }

  watch(
    groupId,
    (id) => {
      group.value = undefined
      missing.value = !id
      tab.value = 'ingress'
      void load()
    },
    { immediate: true }
  )
</script>

<style scoped src="../policy.css"></style>
<style scoped>
  .policy-heading h1 {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-top: 6px;
  }
</style>
