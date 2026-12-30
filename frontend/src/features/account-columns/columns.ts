import { watch } from 'vue'
import type { Column } from '@/components/common/types'

const schedulingFields = new Set(['schedulable', 'capacity', 'priority'])

// Orange 特有：只组合已通过页面显隐设置的字段，不改变原始列定义和存储键。
export function accountColumns(visible: Column[], t: (key: string) => string) {
  const fields = new Map(visible.map(column => [column.key, column]))
  const platform = fields.get('platform_type')
  const scheduling = [...schedulingFields].map(key => fields.get(key)).filter(field => field !== undefined)
  const columns: Column[] = []
  const anchor = fields.has('id') ? 'id' : 'name'
  for (const column of visible) {
    if (column === platform || schedulingFields.has(column.key)) continue
    columns.push(column.key === 'name'
      ? { ...column, label: t('orangeAccountColumns.account'), subColumns: platform ? [platform] : [] }
      : column)
    // 即使隐藏容量，也让其余调度项留在同一位置。
    if (column.key === anchor && scheduling.length) {
      columns.push({ key: 'scheduling', label: t('orangeAccountColumns.scheduling'), subColumns: scheduling })
    }
  }
  return { columns, platform, scheduling }
}

type AccountSort = { sort_by: string; sort_order: 'asc' | 'desc' }

// DataTable 会自行回退并持久化；服务端排序需要同时更新列表请求。
export function useVisibleAccountSort(
  hidden: Set<string>, state: AccountSort, sort: (key: string, order: 'asc' | 'desc') => void
) {
  const needsReset = () => schedulingFields.has(state.sort_by) && hidden.has(state.sort_by)
  // 首次请求前只改初值，不额外加载一页。
  if (needsReset()) {
    state.sort_by = 'name'
    state.sort_order = 'asc'
  }
  watch(needsReset, reset => {
    if (reset) sort('name', 'asc')
  })
}
