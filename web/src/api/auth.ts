import request from '@/utils/http'

export function fetchLogin(params: Api.Auth.LoginParams) {
  return request.post<Api.Auth.LoginResponse>({
    url: '/api/base/login',
    data: { username: params.userName, password: params.password }
  })
}

export function fetchGetUserInfo() {
  return request.get<Api.Auth.UserInfo>({ url: '/api/user/getUserInfo' })
}

export function logout() {
  return request.post<void>({ url: '/api/user/logout', showErrorMessage: false })
}
