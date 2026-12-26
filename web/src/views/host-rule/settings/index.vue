<template>
  <section class="policy-page">
    <header class="policy-heading">
      <div>
        <h1>系统设置</h1>
        <p>查看并切换控制面使用的数据库。切换时会把当前数据复制到目标库，然后重启控制面。</p>
      </div>
      <div class="policy-actions">
        <ElButton :loading="loading" @click="load">刷新</ElButton>
      </div>
    </header>

    <div class="art-card policy-panel settings-current">
      <div>
        <span>当前数据库</span>
        <strong>{{ currentLabel }}</strong>
      </div>
      <div>
        <span>当前库名</span>
        <strong>{{ currentName }}</strong>
      </div>
    </div>

    <div class="art-card policy-panel">
      <ElForm label-position="top" class="settings-form" @submit.prevent>
        <ElFormItem label="数据库类型">
          <ElRadioGroup v-model="form.dbType">
            <ElRadioButton value="sqlite">SQLite</ElRadioButton>
            <ElRadioButton value="mysql">MySQL</ElRadioButton>
            <ElRadioButton value="pgsql">PostgreSQL</ElRadioButton>
          </ElRadioGroup>
        </ElFormItem>

        <template v-if="form.dbType === 'sqlite'">
          <ElFormItem label="数据库目录">
            <ElInput v-model.trim="form.path" aria-label="数据库目录" />
          </ElFormItem>
          <ElFormItem label="库名">
            <ElInput v-model.trim="form.dbName" aria-label="库名" />
          </ElFormItem>
        </template>
        <template v-else>
          <ElFormItem label="地址">
            <ElInput v-model.trim="form.path" aria-label="数据库地址" />
          </ElFormItem>
          <ElFormItem label="端口">
            <ElInput v-model.trim="form.port" aria-label="数据库端口" />
          </ElFormItem>
          <ElFormItem label="库名">
            <ElInput v-model.trim="form.dbName" aria-label="库名" />
          </ElFormItem>
          <ElFormItem label="账号">
            <ElInput v-model.trim="form.username" aria-label="数据库账号" autocomplete="off" />
          </ElFormItem>
          <ElFormItem label="密码">
            <ElInput
              v-model="form.password"
              aria-label="数据库密码"
              type="password"
              show-password
              autocomplete="new-password"
              :placeholder="passwordPlaceholder"
            />
          </ElFormItem>
        </template>
      </ElForm>

      <div class="policy-actions">
        <ElButton :loading="testing" :disabled="switching" @click="test">测试连接</ElButton>
        <ElButton type="primary" :loading="switching" :disabled="testing" @click="switchNow">
          切换数据库
        </ElButton>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
  import { ElMessage, ElMessageBox } from 'element-plus'
  import {
    getDatabase,
    switchDatabase,
    testDatabase,
    type DatabaseSettings,
    type DatabaseSwitch,
    type DatabaseType
  } from '@/api/system-settings'
  import { useUserStore } from '@/store/modules/user'

  defineOptions({ name: 'SystemSettings' })

  const loading = ref(false)
  const testing = ref(false)
  const switching = ref(false)
  const settings = ref<DatabaseSettings>()
  const form = reactive({
    dbType: 'sqlite' as DatabaseType,
    path: '',
    port: '',
    dbName: '',
    username: '',
    password: ''
  })

  const currentLabel = computed(() => labelOf(settings.value?.dbType))
  const currentName = computed(() => {
    const current = settings.value
    if (!current) return '—'
    if (current.dbType === 'sqlite') return `${current.sqlite.path}/${current.sqlite.dbName}.db`
    const endpoint = current.dbType === 'mysql' ? current.mysql : current.pgsql
    return `${endpoint.path}:${endpoint.port}/${endpoint.dbName}`
  })
  const passwordPlaceholder = computed(() => {
    const endpoint = form.dbType === 'mysql' ? settings.value?.mysql : settings.value?.pgsql
    return endpoint?.passwordSet ? '留空则沿用已保存的密码' : '请输入数据库密码'
  })

  function labelOf(dbType?: string) {
    if (dbType === 'mysql') return 'MySQL'
    if (dbType === 'pgsql') return 'PostgreSQL'
    if (dbType === 'sqlite') return 'SQLite'
    return '—'
  }

  function fill(next: DatabaseSettings, dbType = next.dbType) {
    form.dbType = dbType
    form.password = ''
    if (dbType === 'sqlite') {
      form.path = next.sqlite.path
      form.port = ''
      form.dbName = next.sqlite.dbName
      form.username = ''
      return
    }
    const endpoint = dbType === 'mysql' ? next.mysql : next.pgsql
    form.path = endpoint.path
    form.port = endpoint.port || (dbType === 'mysql' ? '3306' : '5432')
    form.dbName = endpoint.dbName
    form.username = endpoint.username || ''
  }

  function payload(overwrite = false): DatabaseSwitch {
    return {
      dbType: form.dbType,
      path: form.path,
      port: form.port,
      dbName: form.dbName,
      username: form.username,
      password: form.password,
      overwrite
    }
  }

  async function load() {
    if (loading.value) return
    loading.value = true
    try {
      settings.value = await getDatabase()
      fill(settings.value)
    } catch {
      // The API client displays the error.
    } finally {
      loading.value = false
    }
  }

  async function test() {
    if (testing.value) return
    testing.value = true
    try {
      await testDatabase(payload())
      ElMessage.success('数据库连接成功')
    } catch {
      // The API client displays the error.
    } finally {
      testing.value = false
    }
  }

  async function switchNow() {
    if (switching.value) return
    try {
      await ElMessageBox.confirm(
        '切换会把当前数据复制到目标数据库，然后重启控制面。目标库如果已有数据，确认后会被当前数据覆盖。',
        '切换数据库',
        { type: 'warning', confirmButtonText: '切换', cancelButtonText: '取消' }
      )
    } catch {
      return
    }
    switching.value = true
    try {
      await switchDatabase(payload(true))
      ElMessage.success('数据库已切换，控制面正在重启')
      await waitForRestart()
      useUserStore().logOut()
    } catch {
      // The API client displays the error.
    } finally {
      switching.value = false
    }
  }

  async function waitForRestart() {
    for (let i = 0; i < 40; i++) {
      await new Promise((resolve) => setTimeout(resolve, 500))
      try {
        const response = await fetch('/api/health', { cache: 'no-store' })
        if (response.ok) return
      } catch {
        // The control plane is restarting.
      }
    }
  }

  watch(
    () => form.dbType,
    (dbType) => {
      if (settings.value) fill(settings.value, dbType)
    }
  )

  onMounted(load)
</script>

<style scoped src="../policy.css"></style>
<style scoped>
  .settings-current {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 16px;
    padding: 18px 20px;
  }

  .settings-current span {
    display: block;
    color: var(--art-gray-600);
    font-size: 13px;
  }

  .settings-current strong {
    display: block;
    margin-top: 6px;
    color: var(--art-gray-900);
    font-size: 16px;
    font-weight: 650;
  }

  .settings-form {
    max-width: 560px;
  }

  @media (width <= 720px) {
    .settings-current {
      grid-template-columns: 1fr;
    }
  }
</style>
