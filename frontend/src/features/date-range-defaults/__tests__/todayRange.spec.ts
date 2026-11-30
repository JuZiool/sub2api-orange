import { afterEach, describe, expect, it, vi } from 'vitest'
import { orangeTodayRange } from '../index'

describe('orangeTodayRange', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('默认范围为本地时区的今天单日区间', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 10, 30, 23, 30, 0))

    expect(orangeTodayRange()).toEqual({ start: '2026-11-30', end: '2026-11-30' })
  })

  it('跨 UTC 日界的凌晨时段仍取本地日期', () => {
    vi.useFakeTimers()
    // 本地 2026-11-30 00:10，UTC 仍是 2026-11-29
    vi.setSystemTime(new Date(2026, 10, 30, 0, 10, 0))

    expect(orangeTodayRange()).toEqual({ start: '2026-11-30', end: '2026-11-30' })
  })

  it('与 DateRangePicker「今天」预设一致：起止相同', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 0, 1, 9, 0, 0))

    const range = orangeTodayRange()
    expect(range.start).toBe('2026-01-01')
    expect(range.end).toBe(range.start)
  })
})
