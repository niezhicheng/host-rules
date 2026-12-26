import type { AppRouteRecord } from '@/types/router'
import { useUserStore } from '@/store/modules/user'
import { asyncRoutes } from '../routes/asyncRoutes'

export class MenuProcessor {
  getMenuList(): AppRouteRecord[] {
    const roles = useUserStore().info.roles ?? []
    return asyncRoutes.filter(({ meta }) => !meta.roles || meta.roles.some((role) => roles.includes(role)))
  }
}
