<template>
  <div class="flex w-full h-screen">
    <LoginLeftView />
    <div class="relative flex-1">
      <AuthTopBar />
      <div class="auth-right-wrap">
        <div class="form">
          <h3 class="title">登录管理控制台</h3>
          <ElForm
            ref="formRef"
            :model="form"
            :rules="rules"
            label-position="top"
            style="margin-top: 25px"
            @submit.prevent="submit"
          >
            <ElFormItem label="账号" prop="userName">
              <ElInput v-model.trim="form.userName" autocomplete="username" class="custom-height" />
            </ElFormItem>
            <ElFormItem label="密码" prop="password">
              <ElInput
                v-model="form.password"
                class="custom-height"
                type="password"
                autocomplete="current-password"
                show-password
              />
            </ElFormItem>
            <ElButton
              class="w-full custom-height mt-4"
              type="primary"
              native-type="submit"
              :loading="loading"
            >
              登录
            </ElButton>
          </ElForm>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { useUserStore } from '@/store/modules/user'
  import { fetchLogin } from '@/api/auth'
  import type { FormInstance, FormRules } from 'element-plus'

  defineOptions({ name: 'Login' })

  const userStore = useUserStore()
  const router = useRouter()
  const route = useRoute()
  const formRef = ref<FormInstance>()
  const loading = ref(false)
  const form = reactive({ userName: 'admin', password: '' })
  const rules: FormRules<Api.Auth.LoginParams> = {
    userName: [{ required: true, message: '请输入账号', trigger: 'blur' }],
    password: [{ required: true, message: '请输入密码', trigger: 'blur' }]
  }

  async function submit() {
    if (loading.value || !(await formRef.value?.validate().catch(() => false))) return
    loading.value = true
    try {
      const { token } = await fetchLogin(form)
      userStore.setToken(token)
      userStore.setLoginStatus(true)
      const target = route.query.redirect
      await router.replace(
        typeof target === 'string' && target.startsWith('/host-rule/') ? target : '/'
      )
    } catch {
      // The API client displays the server error.
    } finally {
      loading.value = false
    }
  }
</script>

<style scoped>
  @import './style.css';
</style>
