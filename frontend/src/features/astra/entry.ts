import { computed, inject } from 'vue'
import { routeLocationKey } from 'vue-router'

// Orange 特有：发布包选用黑洞主题；空值、off、未知配置均走上游入口。
const theme = import.meta.env.VITE_ORANGE_PUBLIC_THEME ?? 'astra'

export function isAstraEntry(name: unknown, selected: string) {
  return selected === 'astra' && (name === 'Home' || name === 'Login' || name === 'Register')
}

export function useAstraEntry() {
  const route = inject(routeLocationKey, null)
  return computed(() => isAstraEntry(route?.name, theme))
}
