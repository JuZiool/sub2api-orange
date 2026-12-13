import { afterEach, describe, expect, it, vi } from 'vitest'

afterEach(() => {
  vi.unstubAllEnvs()
  vi.resetModules()
})

describe('Orange performance build switches', () => {
  it.each([
    ['', false, false, false],
    ['sidebar', true, false, false],
    ['usage,trend', false, true, true],
    ['unknown', false, false, false]
  ])('selects only requested features: %s', async (value, sidebar, usage, trend) => {
    vi.stubEnv('VITE_ORANGE_CONSOLE_PERF', value)
    const { consolePerformance } = await import('../config')
    expect(consolePerformance).toEqual({ sidebar, usage, trend })
  })
})
