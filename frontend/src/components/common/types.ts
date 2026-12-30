/**
 * Common component types
 */

export interface Column {
  key: string
  label: string
  sortable?: boolean
  // Orange 特有：合并列保留可见子项的原排序键；未设置时仍是单列。
  subColumns?: Column[]
  class?: string
  formatter?: (value: any, row: any) => string
}
