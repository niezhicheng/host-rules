<template>
  <ElDialog
    v-model="open"
    title="添加主机"
    width="min(650px, calc(100vw - 32px))"
    :close-on-click-modal="false"
    :close-on-press-escape="!working"
    :show-close="!working"
    @closed="clearSecrets"
  >
    <ElForm v-if="!command" label-position="top" :disabled="working" @submit.prevent="submit">
      <div class="enroll-grid">
        <ElFormItem v-if="registration.platform === 'windows'" label="主机标识">
          <ElInput
            v-model.trim="registration.agentId"
            :disabled="locked"
            maxlength="64"
            placeholder="linux-lab-01"
          />
        </ElFormItem>
        <ElFormItem label="操作系统">
          <ElSelect v-model="registration.platform" :disabled="locked">
            <ElOption label="Linux" value="linux" />
            <ElOption label="Windows" value="windows" />
          </ElSelect>
        </ElFormItem>
        <ElFormItem v-if="registration.platform === 'windows'" label="项目组">
          <ElSelect v-model="registration.projectGroupId" :disabled="locked">
            <ElOption label="默认分组" :value="0" />
            <ElOption
              v-for="group in groups"
              :key="group.ID"
              :label="group.name"
              :value="group.ID"
            />
          </ElSelect>
        </ElFormItem>
      </div>
      <ElFormItem v-if="registration.platform === 'windows'" label="控制面 HTTPS 地址">
        <ElInput v-model.trim="server" placeholder="https://policy.example.com" />
      </ElFormItem>
      <template v-if="registration.platform === 'linux'">
        <div class="enroll-grid">
          <ElFormItem label="SSH 主机地址">
            <ElInput v-model.trim="ssh.host" placeholder="192.168.1.12" />
          </ElFormItem>
          <ElFormItem label="SSH 端口">
            <ElInputNumber v-model="ssh.port" :min="1" :max="65535" :precision="0" />
          </ElFormItem>
          <ElFormItem label="SSH 账号">
            <ElInput v-model.trim="ssh.user" autocomplete="off" />
          </ElFormItem>
          <ElFormItem label="SSH 密码">
            <ElInput
              v-model="ssh.password"
              type="password"
              show-password
              autocomplete="new-password"
            />
          </ElFormItem>
        </div>
      </template>
      <ElAlert
        v-if="enrollment && registration.platform === 'linux'"
        type="info"
        :closable="false"
        title="主机已注册，可在此重新输入 SSH 密码重试安装。"
      />
    </ElForm>
    <div v-else>
      <ElAlert
        type="info"
        :closable="false"
        show-icon
        title="请在目标 Windows 主机上用管理员权限打开 PowerShell 并运行命令。"
      />
      <ElInput
        class="powershell"
        :model-value="command"
        type="textarea"
        :rows="10"
        readonly
        aria-label="PowerShell 安装命令"
      />
    </div>
    <template #footer>
      <ElButton :disabled="working" @click="open = false">{{ command ? '关闭' : '取消' }}</ElButton>
      <ElButton v-if="command" type="primary" @click="copyCommand">复制 PowerShell 命令</ElButton>
      <ElButton v-else type="primary" :loading="working" @click="submit">
        {{
          registration.platform === 'linux'
            ? enrollment
              ? '重试安装'
              : '安装 Linux Agent'
            : '生成 PowerShell 命令'
        }}
      </ElButton>
    </template>
  </ElDialog>
</template>

<script setup lang="ts">
  import { ElMessage } from 'element-plus'
  import {
    installLinux,
    issueHostIdentity,
    registerHost,
    type Enrollment,
    type HostIdentity,
    type HostRegistration,
    type ProjectGroup
  } from '@/api/host-rule'

  const open = defineModel<boolean>({ required: true })
  const props = defineProps<{ groups: ProjectGroup[]; defaultGroup: number }>()
  const emit = defineEmits<{ changed: [] }>()
  const registration = reactive<HostRegistration>({
    agentId: '',
    projectGroupId: 0,
    platform: 'linux'
  })
  const server = ref('')
  const ssh = reactive({
    host: '',
    port: 22,
    user: 'root',
    password: ''
  })
  const enrollment = ref<Enrollment>()
  const command = ref('')
  const working = ref(false)
  const locked = computed(() => !!enrollment.value)

  watch(open, (visible) => {
    if (!visible) return
    clearSecrets()
    Object.assign(registration, {
      agentId: '',
      projectGroupId: props.defaultGroup,
      platform: 'linux'
    })
    Object.assign(ssh, {
      host: '',
      port: 22,
      user: 'root'
    })
    server.value = location.protocol === 'https:' ? location.origin : ''
  })

  function clearSecrets() {
    ssh.password = ''
    enrollment.value = undefined
    command.value = ''
  }

  function controlURL() {
    try {
      const url = new URL(server.value)
      if (
        url.protocol === 'https:' &&
        !url.username &&
        !url.password &&
        url.pathname === '/' &&
        !url.href.includes('?') &&
        !url.href.includes('#')
      )
        return url.origin
    } catch {
      // The user can correct the URL in the dialog.
    }
    return ''
  }

  async function submit() {
    if (working.value) return
    const linux = registration.platform === 'linux'
    const address = linux ? location.origin : controlURL()
    if (linux) {
      if (location.protocol !== 'https:') {
        ElMessage.warning('请通过 HTTPS 控制台安装 Linux Agent')
        return
      }
      if (!ssh.host || !ssh.port || !ssh.user || !ssh.password) {
        ElMessage.warning('请填写 SSH 地址、端口、账号和密码')
        return
      }
      if (!registration.agentId) {
        registration.agentId = `linux-${crypto.randomUUID()}`
      }
    } else if (!/^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(registration.agentId) || !address) {
      ElMessage.warning('请填写有效的主机标识和 HTTPS 控制面地址')
      return
    }
    working.value = true
    try {
      if (!enrollment.value) {
        enrollment.value = await registerHost({ ...registration })
        emit('changed')
      }
      const { agentId: id, platform } = enrollment.value
      if (platform === 'linux') {
        try {
          await installLinux({ ...ssh, agentId: id, server: address })
        } catch (error) {
          enrollment.value = undefined
          registration.agentId = ''
          emit('changed')
          throw error
        }
        ElMessage.success('Linux Agent 服务已启动，等待主机首次上报')
        emit('changed')
        open.value = false
      } else {
        const identity = await issueHostIdentity(id)
        command.value = makeWindowsCommand(address, identity)
      }
    } catch {
      // Validation and request errors are shown by the client.
    } finally {
      ssh.password = ''
      working.value = false
    }
  }

  function makeWindowsCommand(address: string, identity: HostIdentity) {
    const quote = (value: string) => `'${value.replaceAll("'", "''")}'`
    const url = quote(address + '/api/agent/downloadWindows')
    const ca = identity.ca
    const download = ca
      ? [
          "    $caFile = Join-Path $agentDir 'control-ca.pem'",
          `    [IO.File]::WriteAllBytes($caFile, [Convert]::FromBase64String(${quote(ca)}))`,
          `    & curl.exe --fail --silent --show-error --cacert $caFile --cert $certFile --key $keyFile -H ('X-Agent-ID: ' + ${quote(identity.agentId)}) -o $agent ${url}`,
          "    if ($LASTEXITCODE -ne 0) { throw 'Agent download failed' }"
        ]
      : [
          `    & curl.exe --fail --silent --show-error --cert $certFile --key $keyFile -H ('X-Agent-ID: ' + ${quote(identity.agentId)}) -o $agent ${url}`,
          "    if ($LASTEXITCODE -ne 0) { throw 'Agent download failed' }"
        ]
    return [
      '& {',
      "  $ErrorActionPreference = 'Stop'",
      '  $identity = [Security.Principal.WindowsIdentity]::GetCurrent()',
      '  $principal = New-Object Security.Principal.WindowsPrincipal -ArgumentList $identity',
      "  if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'Run this command in an Administrator PowerShell.' }",
      "  $agentDir = Join-Path $env:LOCALAPPDATA 'HostRuleAgent'",
      '  New-Item -ItemType Directory -Path $agentDir -Force | Out-Null',
      "  $certFile = Join-Path $agentDir 'agent.crt'",
      "  $keyFile = Join-Path $agentDir 'agent.key'",
      `  [IO.File]::WriteAllBytes($certFile, [Convert]::FromBase64String(${quote(identity.certificate)}))`,
      `  [IO.File]::WriteAllBytes($keyFile, [Convert]::FromBase64String(${quote(identity.key)}))`,
      "  $agent = Join-Path $agentDir 'host-agent.exe'",
      ...download,
      `  & $agent -server ${quote(address)} -id ${quote(identity.agentId)} -mode 'enforce' -cert-file $certFile -key-file $keyFile${ca ? ' -ca-file $caFile' : ''}`,
      '}'
    ].join('\n')
  }

  async function copyCommand() {
    try {
      await navigator.clipboard.writeText(command.value)
      ElMessage.success('已复制 PowerShell 命令')
    } catch {
      ElMessage.warning('浏览器无法访问剪贴板，请在命令框中手动复制')
    }
  }
</script>

<style scoped>
  .enroll-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: 16px;
  }

  .powershell {
    margin-top: 14px;
  }

  .powershell :deep(textarea) {
    font-family: monospace;
  }

  small {
    color: var(--art-gray-600);
    line-height: 1.5;
  }

  @media (max-width: 520px) {
    .enroll-grid {
      grid-template-columns: 1fr;
    }
  }
</style>
