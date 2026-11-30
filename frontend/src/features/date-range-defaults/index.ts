/**
 * Orange 特有：页面默认时间范围。
 *
 * 上游（`参考项目/sub2api`）把默认时间范围写死在各页面里：
 * - 管理端仪表盘 / 管理端使用记录 / 用户端使用记录：`getLast24HoursRangeDates()`，即「昨天~今天」两天；
 * - 用户端仪表盘：近 7 天（`Date.now() - 6 * 86400000` ~ 今天）。
 *
 * Orange 端统一改为「今天」单日区间，用户端与管理员端显示一致（下拉按钮直接显示「今天」）。
 *
 * 上游页面只保留一行挂载：`const defaultRange = orangeTodayRange()`，
 * 需要回到上游行为时把该行改回上游原实现即可（本文件不承载上游逻辑）。
 */
import { formatDateLocalInput } from '@/utils/format'

export interface OrangeDateRange {
  /** 开始日期，格式 YYYY-MM-DD（本地时区） */
  start: string
  /** 结束日期，格式 YYYY-MM-DD（本地时区） */
  end: string
}

/**
 * Orange 特有：默认时间范围「今天」。
 *
 * 使用本地时区格式化，避免 UTC 日界导致凌晨时段显示成昨天；
 * 与 `DateRangePicker` 的「今天」预设（`today`）计算结果一致，因此按钮会自动显示「今天」。
 */
export function orangeTodayRange(): OrangeDateRange {
  const today = formatDateLocalInput(new Date())
  return { start: today, end: today }
}
