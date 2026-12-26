import request from '@/utils/http'

export type DatabaseType = 'sqlite' | 'mysql' | 'pgsql'

export interface DatabaseEndpoint {
  path: string
  port?: string
  dbName: string
  username?: string
  passwordSet: boolean
}

export interface DatabaseSettings {
  dbType: DatabaseType
  sqlite: DatabaseEndpoint
  mysql: DatabaseEndpoint
  pgsql: DatabaseEndpoint
}

export interface DatabaseSwitch {
  dbType: DatabaseType
  path: string
  port?: string
  dbName: string
  username?: string
  password?: string
  overwrite?: boolean
}

export function getDatabase() {
  return request.get<DatabaseSettings>({ url: '/api/system/getDatabase' })
}

export function testDatabase(data: DatabaseSwitch) {
  return request.post<void>({ url: '/api/system/testDatabase', data, timeout: 20_000 })
}

export function switchDatabase(data: DatabaseSwitch) {
  return request.post<{ restarting: boolean }>({
    url: '/api/system/switchDatabase',
    data,
    timeout: 60_000
  })
}
