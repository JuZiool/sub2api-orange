import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import type { AdminUsageLog } from '@/types'
import { getMyOrangeFirstToken, getOrangeFirstToken } from '@/api/orange'
import zh from '@/i18n/locales/zh/orangeFirstToken'
import en from '@/i18n/locales/en/orangeFirstToken'
import { firstTokenStages, formatBodySize, type FirstTokenDetail } from '../firstToken'
import UsageFirstToken from '../UsageFirstToken.vue'

vi.mock('@/api/orange', () => ({ getOrangeFirstToken: vi.fn(), getMyOrangeFirstToken: vi.fn() }))

const example: FirstTokenDetail = {
  first_token_ms: 12380, prepare_ms: 80, connection_ms: 210, write_ms: 6320, headers_ms: 1240,
  output_ms: 4530, request_bytes: 40000, sent_bytes: 145, request_encoding: 'gzip',
  response_encoding: 'identity', protocol: 'HTTP/2', reused: true, other_in_flight: 2, switches: 0, attempts: 1
}
const row = { id: 52, first_token_ms: 12380, input_tokens: 3000, cache_creation_tokens: 281, cache_read_tokens: 239300,
  model: 'example-model', created_at: '2026-12-27T11:48:26Z' } as AdminUsageLog
function render(locale = 'zh', admin = true) {
  const i18n = createI18n({ legacy: false, locale, messages: { zh, en } })
  return mount(UsageFirstToken, {
    attachTo: document.body,
    global: { plugins: [i18n] },
    props: { row, text: '12.38s', tone: 'text-orange-500', admin }
  })
}
const popup = () => document.querySelector('[role=tooltip]')

afterEach(() => {
  vi.useRealTimers()
  vi.resetAllMocks()
})

describe('Orange first token details', () => {
  it('loads on demand, pins on click, dismisses on Escape and reuses a measured result', async () => {
    vi.mocked(getOrangeFirstToken).mockResolvedValue(example)
    const w = render()
    try {
      expect(getOrangeFirstToken).not.toHaveBeenCalled()
      await w.get('button').trigger('click')
      await flushPromises()
      expect(getOrangeFirstToken).toHaveBeenCalledWith(52, expect.any(AbortSignal))
      expect(getMyOrangeFirstToken).not.toHaveBeenCalled()
      const content = popup()?.textContent
      for (const label of ['网关处理', '连接上游', '发送上游请求', '等待上游响应', '等待首字输出']) expect(content).toContain(label)
      expect(content).not.toContain('耗时最长')
      expect(content).not.toContain('请求体大小')
      for (const value of ['12.38s', '6.320 s', '51.1%', '242,581 tokens', '3,281 tokens', '39.1 KiB → 145 B', 'gzip / 未压缩', 'HTTP/2 · 复用']) {
        expect(content).toContain(value)
      }
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
      await flushPromises()
      expect(popup()).toBeNull()
      await w.get('button').trigger('click')
      expect(getOrangeFirstToken).toHaveBeenCalledTimes(1)
      document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }))
      await flushPromises()
      expect(popup()).toBeNull()
    } finally { w.unmount() }
  })

  it('explains personal timings and highlights the longest step without showing internal diagnostics', async () => {
    vi.mocked(getMyOrangeFirstToken).mockResolvedValue({
      first_token_ms: 12380, prepare_ms: 80, connection_ms: 0, write_ms: 210, headers_ms: 12088, output_ms: 2,
      request_bytes: 10800000
    })
    const w = render('zh', false)
    try {
      await w.get('button').trigger('click')
      await flushPromises()
      expect(getMyOrangeFirstToken).toHaveBeenCalledWith(row.id, expect.any(AbortSignal))
      expect(getOrangeFirstToken).not.toHaveBeenCalled()
      const content = popup()?.textContent
      for (const value of ['example-model', '12.088 s', '0.000 s', '97.6%', '242,581 tokens', '3,281 tokens']) {
        expect(content).toContain(value)
      }
      for (const key of ['prepare', 'connection', 'write', 'headers', 'output'] as const) {
        expect(content).toContain(zh.orangeFirstToken.explain[key])
      }
      expect(content).toMatch(/等待上游响应\s*耗时最长/)
      expect(content).toMatch(/请求体大小\s*10\.30 MiB/)
      expect(content).not.toMatch(/换号次数|同账号其他在途|上游连接|原始 → 发送|压缩/)
    } finally { w.unmount() }
  })

  it('clears admin details when switching to a personal record with the same ID', async () => {
    vi.mocked(getOrangeFirstToken).mockResolvedValue(example)
    vi.mocked(getMyOrangeFirstToken).mockResolvedValue(null)
    const w = render()
    try {
      await w.get('button').trigger('click')
      await flushPromises()
      expect(popup()?.textContent).toContain('换号次数')
      await w.setProps({ admin: false })
      expect(popup()).toBeNull()
      await w.get('button').trigger('click')
      await flushPromises()
      expect(popup()?.textContent).toContain(zh.orangeFirstToken.userEmpty)
      expect(popup()?.textContent).not.toContain('请求体大小')
      expect(popup()?.textContent).not.toContain('换号次数')
      expect(getOrangeFirstToken).toHaveBeenCalledTimes(1)
    } finally { w.unmount() }
  })

  it.each([[null, '—'], [0, '0 B'], [4096, '4.0 KiB']] as const)('formats a personal request of %s bytes', async (bytes, expected) => {
    vi.mocked(getMyOrangeFirstToken).mockResolvedValue({ ...example, request_bytes: bytes })
    const w = render('en', false)
    try {
      await w.get('button').trigger('click')
      await flushPromises()
      const label = Array.from(popup()!.querySelectorAll('dt')).find(dt => dt.textContent === 'Request body size')
      expect(label?.nextElementSibling?.textContent).toBe(expected)
      expect(popup()?.textContent).not.toContain('145 B')
    } finally { w.unmount() }
  })

  it.each([null, 6000])('does not highlight partial or tied timings (headers %s)', async headers => {
    vi.mocked(getMyOrangeFirstToken).mockResolvedValue({
      first_token_ms: 12380, prepare_ms: 180, connection_ms: 0, write_ms: 6000, headers_ms: headers, output_ms: 200,
      request_bytes: null
    })
    const w = render('en', false)
    try {
      await w.get('button').trigger('click')
      await flushPromises()
      expect(popup()?.textContent).toContain(en.orangeFirstToken.explain.output)
      expect(popup()?.textContent).not.toContain('Longest')
      if (headers == null) expect(popup()?.textContent).toContain('Unattributed')
    } finally { w.unmount() }
  })

  it('delays hover, cancels brief passes and keeps older records honest', async () => {
    vi.useFakeTimers()
    vi.mocked(getOrangeFirstToken).mockResolvedValue(null)
    const w = render('en')
    try {
      const button = w.get('button')
      await button.trigger('mouseenter')
      await button.trigger('mouseleave')
      await vi.advanceTimersByTimeAsync(200)
      expect(getOrangeFirstToken).not.toHaveBeenCalled()
      await button.trigger('mouseenter')
      await vi.advanceTimersByTimeAsync(200)
      expect(popup()?.textContent).toContain('No timing breakdown')
      expect(popup()?.textContent).not.toContain('Write request')
      await button.trigger('mouseleave')
      await vi.advanceTimersByTimeAsync(200)
      expect(popup()).toBeNull()
    } finally { w.unmount() }
  })

  it('retries errors and discards late data when the row changes', async () => {
    let resolveLate!: (value: FirstTokenDetail) => void
    vi.mocked(getOrangeFirstToken).mockRejectedValueOnce(new Error('timeout'))
      .mockReturnValueOnce(new Promise(resolve => { resolveLate = resolve }))
      .mockResolvedValueOnce(null)
    const w = render()
    try {
      const button = w.get('button')
      await button.trigger('click')
      await flushPromises()
      expect(popup()?.textContent).toContain('加载失败')
      await button.trigger('click')
      await button.trigger('click')
      await w.setProps({ row: { ...row, id: 53 } })
      expect(vi.mocked(getOrangeFirstToken).mock.calls[1][1]?.aborted).toBe(true)
      await button.trigger('click')
      resolveLate(example)
      await flushPromises()
      expect(popup()?.textContent).toContain('没有分段数据')
    } finally { w.unmount() }
  })

  it('uses seconds including millisecond precision and keeps encoding time separate', async () => {
    vi.mocked(getOrangeFirstToken).mockResolvedValue({ ...example, headers_ms: 6514, output_ms: 2, connection_ms: 0,
      compression_verified: true, compression_us: 345, sent_bytes: 15000 })
    const w = render()
    try {
      await w.get('button').trigger('click')
      await flushPromises()
      const content = popup()?.textContent
      for (const value of ['6.514 s', '0.002 s', '0.000 s', '<0.001 s', '62.5%']) expect(content).toContain(value)
      expect(content).not.toContain(' ms')
    } finally { w.unmount() }
  })

  it.each([
    ['compressed', 39999, '1 B · <0.1%'],
    ['not_smaller', 40000, '压缩后未变小'],
    ['savings', 40000, '节省不足 10%（旧策略）']
  ] as const)('displays %s without rewriting older compression decisions', async (reason, sent, expected) => {
    vi.mocked(getOrangeFirstToken).mockResolvedValue({ ...example, compression_verified: true,
      compression_reason: reason, sent_bytes: sent, request_encoding: sent === 40000 ? 'identity' : 'zstd' })
    const w = render()
    try {
      await w.get('button').trigger('click')
      await flushPromises()
      expect(popup()?.textContent).toContain(expected)
    } finally { w.unmount() }
  })

  it('separates missing time, zero and retries', () => {
    const stages = firstTokenStages({ ...example, write_ms: null, attempts: 2 })
    expect(stages[0].key).toBe('retry')
    expect(stages.at(-1)).toMatchObject({ key: 'unknown', ms: 6320 })
    expect(stages[2].ms).toBeNull()
    expect(formatBodySize(null)).toBe('—')
    expect(formatBodySize(0)).toBe('0 B')
    expect(formatBodySize(1048576)).toBe('1.00 MiB')
  })
})
