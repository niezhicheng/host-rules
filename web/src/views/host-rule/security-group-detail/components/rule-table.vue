<template>
  <div class="detail-section">
    <div class="detail-toolbar">
      <p>{{ hint }}</p>
      <div class="policy-actions">
        <slot name="actions" />
        <ElButton type="primary" @click="edit()">添加规则</ElButton>
      </div>
    </div>
    <ElTable :data="rules" row-key="ID" :empty-text="emptyText">
      <ElTableColumn label="授权策略" width="100">
        <template #default="{ row }">
          <ElTag :type="row.action === 'allow' ? 'success' : 'danger'" effect="plain">
            {{ row.action === 'allow' ? '允许' : '拒绝' }}
          </ElTag>
        </template>
      </ElTableColumn>
      <ElTableColumn prop="priority" label="优先级" width="90" />
      <ElTableColumn label="协议类型" width="120">
        <template #default="{ row }">{{ protocolLabels[row.protocol as RuleProtocol] }}</template>
      </ElTableColumn>
      <ElTableColumn label="端口范围" width="130">
        <template #default="{ row }">{{ portLabel(row) }}</template>
      </ElTableColumn>
      <ElTableColumn
        :label="direction === 'ingress' ? '授权对象（源）' : '授权对象（目的）'"
        min-width="190"
      >
        <template #default="{ row }">{{ cidrLabel(row.cidr) }}</template>
      </ElTableColumn>
      <ElTableColumn prop="description" label="描述" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">{{ row.description || '—' }}</template>
      </ElTableColumn>
      <ElTableColumn label="操作" width="160">
        <template #default="{ row }">
          <ElButton link type="primary" @click="edit(row)">编辑</ElButton>
          <ElButton link type="primary" @click="edit(row, true)">复制</ElButton>
          <ElButton link type="danger" :disabled="working" @click="remove(row)">删除</ElButton>
        </template>
      </ElTableColumn>
    </ElTable>

    <ElDialog
      v-model="dialog"
      :title="`${selected ? '编辑' : '添加'}${direction === 'ingress' ? '入' : '出'}方向规则`"
      width="min(560px, calc(100vw - 32px))"
      :close-on-click-modal="false"
    >
      <ElForm
        ref="formRef"
        :model="form"
        :rules="validation"
        label-width="110px"
        @submit.prevent="save"
      >
        <ElFormItem label="授权策略" prop="action">
          <ElRadioGroup v-model="form.action">
            <ElRadioButton value="allow">允许</ElRadioButton>
            <ElRadioButton value="deny">拒绝</ElRadioButton>
          </ElRadioGroup>
        </ElFormItem>
        <ElFormItem label="优先级" prop="priority">
          <ElInputNumber v-model="form.priority" :min="1" :max="100" :precision="0" />
          <span class="policy-field-hint">1 最先匹配；同优先级时拒绝优先</span>
        </ElFormItem>
        <ElFormItem label="协议类型" prop="protocol">
          <ElSelect v-model="form.protocol" @change="protocolChanged">
            <ElOption
              v-for="(label, value) in protocolLabels"
              :key="value"
              :label="label"
              :value="value"
            />
          </ElSelect>
        </ElFormItem>
        <ElFormItem label="端口范围" prop="ports">
          <ElInput
            v-model.trim="form.ports"
            :disabled="!hasPorts"
            :placeholder="hasPorts ? '例如 22 或 8000/9000' : '全部'"
          >
            <template v-if="hasPorts" #append>
              <ElDropdown trigger="click" @command="(port: string) => (form.ports = port)">
                <ElButton>常用端口</ElButton>
                <template #dropdown>
                  <ElDropdownMenu>
                    <ElDropdownItem
                      v-for="item in commonPorts"
                      :key="item.port"
                      :command="item.port"
                    >
                      {{ item.label }}（{{ item.port }}）
                    </ElDropdownItem>
                  </ElDropdownMenu>
                </template>
              </ElDropdown>
            </template>
          </ElInput>
        </ElFormItem>
        <ElFormItem
          :label="direction === 'ingress' ? '授权对象（源）' : '授权对象（目的）'"
          prop="cidr"
        >
          <ElInput v-model.trim="form.cidr" placeholder="0.0.0.0/0、::/0 或 192.168.0.0/16" />
        </ElFormItem>
        <ElFormItem label="描述" prop="description">
          <ElInput v-model.trim="form.description" maxlength="256" show-word-limit />
        </ElFormItem>
      </ElForm>
      <template #footer>
        <ElButton :disabled="working" @click="dialog = false">取消</ElButton>
        <ElButton type="primary" :loading="working" @click="save">保存</ElButton>
      </template>
    </ElDialog>
  </div>
</template>

<script setup lang="ts">
  import { ElMessage, ElMessageBox, type FormInstance, type FormRules } from 'element-plus'
  import type { Model } from '@/api/host-rule'
  import {
    cidrLabel,
    deleteHostRule,
    deleteSecurityRule,
    portLabel,
    protocolLabels,
    saveHostRule,
    saveSecurityRule,
    type RuleAction,
    type RuleDirection,
    type RuleFields,
    type RuleOwner,
    type RuleProtocol
  } from '@/api/security-group'

  type Rule = Model & RuleFields

  const props = defineProps<{ owner: RuleOwner; direction: RuleDirection; rules: Rule[] }>()
  const emit = defineEmits<{ changed: [] }>()
  const onHost = computed(() => props.owner.kind === 'host')

  interface RuleForm {
    action: RuleAction
    priority: number
    protocol: RuleProtocol
    ports: string
    cidr: string
    description: string
  }

  const commonPorts = [
    { label: 'SSH', port: '22' },
    { label: 'RDP', port: '3389' },
    { label: 'HTTP', port: '80' },
    { label: 'HTTPS', port: '443' },
    { label: 'MySQL', port: '3306' },
    { label: 'PostgreSQL', port: '5432' },
    { label: 'Redis', port: '6379' }
  ]
  const dialog = ref(false)
  const working = ref(false)
  const selected = ref<Rule>()
  const formRef = ref<FormInstance>()
  const form = ref<RuleForm>(emptyForm())
  const hasPorts = computed(() => form.value.protocol === 'tcp' || form.value.protocol === 'udp')
  const hint = computed(() => {
    if (onHost.value)
      return props.direction === 'ingress'
        ? '主机规则仅作用于当前主机，并优先于安全组规则匹配。入方向默认拒绝，未命中允许规则的入方向连接将被拒绝。'
        : '主机规则仅作用于当前主机，并优先于安全组规则匹配。出方向默认允许，仅在需要限制访问时添加拒绝规则。'
    return props.direction === 'ingress'
      ? '入方向默认拒绝：未命中允许规则的入方向连接将被拒绝，已建立连接的回包不受影响。'
      : '出方向默认允许：仅在需要限制主机访问外部地址时添加拒绝规则。'
  })
  const emptyText = computed(() => {
    if (onHost.value)
      return props.direction === 'ingress' ? '暂无入方向主机规则' : '暂无出方向主机规则'
    return props.direction === 'ingress'
      ? '暂无入方向规则，所有入方向连接都会被拒绝'
      : '暂无出方向规则，允许全部出方向连接'
  })
  const target = computed(() => (onHost.value ? '当前主机' : '关联主机'))

  function emptyForm(): RuleForm {
    return {
      action: props.direction === 'ingress' ? 'allow' : 'deny',
      priority: 1,
      protocol: 'tcp',
      ports: '',
      cidr: '0.0.0.0/0',
      description: ''
    }
  }

  function parsePorts(value: string): [number, number] | undefined {
    const match = /^(\d{1,5})(?:\/(\d{1,5}))?$/.exec(value)
    if (!match) return
    const from = Number(match[1])
    const to = Number(match[2] ?? match[1])
    return from >= 1 && from <= to && to <= 65535 ? [from, to] : undefined
  }

  const validation: FormRules<RuleForm> = {
    priority: [
      { required: true, type: 'integer', min: 1, max: 100, message: '优先级须为 1 到 100' }
    ],
    ports: [
      {
        validator: (_rule, value: string, callback) =>
          !hasPorts.value || parsePorts(value)
            ? callback()
            : callback(new Error('请输入 1 到 65535 之间的端口，例如 22 或 8000/9000')),
        trigger: 'blur'
      }
    ],
    cidr: [{ required: true, message: '请输入授权对象', trigger: 'blur' }]
  }

  function protocolChanged() {
    if (!hasPorts.value) form.value.ports = ''
    formRef.value?.clearValidate('ports')
  }

  async function edit(rule?: Rule, copy = false) {
    selected.value = copy ? undefined : rule
    form.value = rule
      ? {
          action: rule.action,
          priority: rule.priority,
          protocol: rule.protocol,
          ports:
            rule.protocol === 'tcp' || rule.protocol === 'udp'
              ? rule.portFrom === rule.portTo
                ? String(rule.portFrom)
                : `${rule.portFrom}/${rule.portTo}`
              : '',
          cidr: rule.cidr,
          description: rule.description
        }
      : emptyForm()
    dialog.value = true
    await nextTick()
    formRef.value?.clearValidate()
  }

  async function save() {
    if (working.value || !(await formRef.value?.validate().catch(() => false))) return
    const [portFrom, portTo] = hasPorts.value ? parsePorts(form.value.ports)! : [0, 0]
    working.value = true
    const fields: RuleFields = {
      direction: props.direction,
      action: form.value.action,
      priority: form.value.priority,
      protocol: form.value.protocol,
      portFrom,
      portTo,
      cidr: form.value.cidr,
      description: form.value.description
    }
    try {
      if (props.owner.kind === 'host')
        await saveHostRule({ ...fields, hostId: props.owner.id }, selected.value?.ID)
      else
        await saveSecurityRule({ ...fields, securityGroupId: props.owner.id }, selected.value?.ID)
      dialog.value = false
      ElMessage.success(`规则已保存并下发至${target.value}`)
      emit('changed')
    } catch {
      // Keep the dialog open for correction.
    } finally {
      working.value = false
    }
  }

  async function remove(rule: Rule) {
    if (working.value) return
    try {
      await ElMessageBox.confirm(
        `删除规则 ${protocolLabels[rule.protocol]} ${portLabel(rule)} ${rule.cidr}？删除后立即对${target.value}生效。`,
        '删除规则',
        { type: 'warning' }
      )
    } catch {
      return
    }
    working.value = true
    try {
      if (onHost.value) await deleteHostRule(rule.ID)
      else await deleteSecurityRule(rule.ID)
      ElMessage.success('规则已删除')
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
