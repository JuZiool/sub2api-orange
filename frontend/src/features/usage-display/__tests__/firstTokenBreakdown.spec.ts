import { describe, expect, it } from 'vitest'
import type { FirstTokenTiming } from '../firstToken'
import { firstTokenBreakdown } from '../firstTokenBreakdown'

const example: FirstTokenTiming = {
  pre_forward_ms: 920, inbound_read_ms: 720, includes_wait: false,
  first_token_ms: 3080, prepare_ms: 40, connection_ms: 16, write_ms: 84,
  headers_ms: 2900, output_ms: 40, request_bytes: null
}

describe('Orange gateway and forwarding TTFT', () => {
  it.each([
    [920, 720, 240, 4000],
    [1420, 1220, 240, 4500],
    [1420, 720, 740, 4500],
    [0, 0, 40, 3080]
  ])('counts upload just once with pre-forward %i and read time %i', (pre, read, gateway, total) => {
    const b = firstTokenBreakdown({ ...example, pre_forward_ms: pre, inbound_read_ms: read })
    expect(b.totalMs).toBe(total)
    expect(b.stages.map(s => s.ms)).toEqual([read, gateway, 16, 84, 2900, 40])
    expect(b.stages.reduce((sum, s) => sum + (s.ms ?? 0), 0)).toBe(total)
    expect(b.stages.reduce((sum, s) => sum + s.percent, 0)).toBeCloseTo(100)
    expect(b.longest).toBe('headers')
    expect(b.incomplete).toBe(false)
  })

  it.each([
    ['write_ms', 'write'], ['headers_ms', 'headers'], ['output_ms', 'output']
  ] as const)('changes only %s for a longer upstream phase', (field, key) => {
    const b = firstTokenBreakdown({ ...example, first_token_ms: 3580, [field]: example[field]! + 500 })
    expect(b.totalMs).toBe(4500)
    expect(b.stages.map(s => s.ms)).toEqual(firstTokenBreakdown(example).stages.map(s => s.ms! + (s.key === key ? 500 : 0)))
  })

  it.each([null, undefined, -1, Number.NaN, 0.5, 921])('leaves both inbound and gateway unknown on an unreliable read (%s)', inbound => {
    const b = firstTokenBreakdown({ ...example, inbound_read_ms: inbound })
    expect(b.totalMs).toBe(4000)
    expect(b.stages.map(s => s.ms)).toEqual([null, null, 16, 84, 2900, 40, 960])
    expect(b.stages.at(-1)).toMatchObject({ key: 'unknown', percent: 24 })
    expect(b.incomplete).toBe(true)
    expect(b.longest).toBeUndefined()
  })

  it.each([undefined, null, -5, Number.NaN])('keeps the original five stages without a reliable ingress timestamp (%s)', pre => {
    const b = firstTokenBreakdown({ ...example, pre_forward_ms: pre })
    expect(b.totalMs).toBe(3080)
    expect(b.stages.map(s => s.ms)).toEqual([40, 16, 84, 2900, 40])
    expect(b.stages[3].percent).toBeCloseTo(2900 / 3080 * 100)
    expect(b.longest).toBeUndefined()
  })

  it('preserves measured data without guessing preparation time or hiding overlap inside the pre-forward interval', () => {
    expect(firstTokenBreakdown({ ...example, prepare_ms: null }).stages.map(s => s.ms))
      .toEqual([720, null, 16, 84, 2900, 40, 240])
    expect(firstTokenBreakdown({ ...example, write_ms: -1 }).stages.map(s => s.ms))
      .toEqual([720, 240, 16, null, 2900, 40, 84])
    const b = firstTokenBreakdown({ ...example, write_ms: 85 })
    expect(b.stages.map(s => s.ms)).toEqual([720, null, null, null, null, null, 3280])
    expect(b.totalMs).toBe(4000)
    expect(b.incomplete).toBe(true)
    expect(b.longest).toBeUndefined()
  })

  it('distinguishes all zero timings from missing data and rejects invalid totals', () => {
    const b = firstTokenBreakdown({
      ...example, pre_forward_ms: 0, inbound_read_ms: 0, first_token_ms: 0, prepare_ms: 0,
      connection_ms: 0, write_ms: 0, headers_ms: 0, output_ms: 0
    })
    expect(b.totalMs).toBe(0)
    expect(b.stages).toHaveLength(6)
    expect(b.stages.every(s => s.ms === 0 && s.percent === 0)).toBe(true)
    expect(b.incomplete).toBe(false)
    expect(b.longest).toBeUndefined()
    expect(firstTokenBreakdown({ ...example, first_token_ms: -1 }))
      .toMatchObject({ stages: [], totalMs: null, incomplete: true })
  })
})
