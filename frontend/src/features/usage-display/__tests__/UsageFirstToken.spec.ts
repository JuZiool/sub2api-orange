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
const complete: FirstTokenDetail = {
  ...example, pre_forward_ms: 920, inbound_read_ms: 720, includes_retry: false, first_token_ms: 3080,
  prepare_ms: 40, connection_ms: 16, write_ms: 84, headers_ms: 2900, output_ms: 40, compression_us: 345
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
  it('shows the same six steps and exact denominator on a new admin record without changing the table', async () => {
    vi.mocked(getOrangeFirstToken).mockResolvedValue(complete)
    const w = render()
    try {
      await w.setProps({ text: '3.08s', row: { ...row, first_token_ms: 3080 } })
      await w.get('button').trigger('click')
      await flushPromises()
      expect(w.get('button').text()).toBe('3.08s')
      const content = popup()!.textContent!
      expect(content).toMatch(/本站首字\s*4\.000 s/)
      expect(content).toMatch(/转发前 0\.920 s\s*\+ 表中首字 3\.080 s/)
      expect(content).toMatch(/用户上传\s*0\.720 s\s*18\.0%/)
      expect(content).toMatch(/网关处理\s*0\.240 s\s*6\.0%/)
      expect(content).toMatch(/连接上游\s*0\.016 s\s*0\.4%/)
      expect(content).toMatch(/上游上传\s*0\.084 s\s*2\.1%/)
      expect(content).toMatch(/上游响应\s*耗时最长\s*2\.900 s\s*72\.5%/)
      expect(content).toMatch(/首字返回\s*0\.040 s\s*1\.0%/)
      expect(content).toContain('压缩耗时（已含在网关处理）')
      expect(content).toContain(zh.orangeFirstToken.note)
      expect(content).not.toContain(zh.orangeFirstToken.explain.inbound)
      const bars = popup()!.querySelectorAll<HTMLElement>('[aria-hidden=true] > div')
      expect(Array.from(bars, bar => bar.style.width)).toEqual(['18%', '6%', '0.4%', '2.1%', '72.5%', '1%'])
    } finally { w.unmount() }
  })

  it.each([true, false])('distinguishes retries and prior waits (admin %s)', async admin => {
    vi.mocked(getOrangeFirstToken).mockResolvedValue({ ...complete, includes_retry: true })
    vi.mocked(getMyOrangeFirstToken).mockResolvedValue({ ...complete, includes_wait: true })
    const w = render('zh', admin)
    try {
      await w.get('button').trigger('click')
      await flushPromises()
      const content = popup()!.textContent!
      expect(content).toContain(admin ? '网关处理及重试' : '网关处理及等待')
      expect(content).toContain(admin ? zh.orangeFirstToken.retryNote : zh.orangeFirstToken.explain.wait)
      expect(content).not.toContain('耗时最长')
      if (!admin) expect(content).not.toMatch(/重试|前序尝试|换号次数|在途/)
    } finally { w.unmount() }
  })

  it('keeps a valid site total and shows unknown time when the inbound read is unreliable', async () => {
    vi.mocked(getOrangeFirstToken).mockResolvedValue({ ...complete, inbound_read_ms: 921 })
    const w = render('en')
    try {
      await w.get('button').trigger('click')
      await flushPromises()
      const content = popup()!.textContent!
      expect(content).toContain('4.000 s')
      expect(content).toMatch(/User upload\s*—\s*—/)
      expect(content).toMatch(/Gateway processing\s*—\s*—/)
      expect(content).toMatch(/Unattributed\s*0\.960 s\s*24\.0%/)
      expect(content).toContain(en.orangeFirstToken.incomplete)
      expect(content).not.toContain('Longest')
    } finally { w.unmount() }
  })

  it('scrolls overflowing details from the keyboard and dismisses on Tab', async () => {
    vi.mocked(getMyOrangeFirstToken).mockResolvedValue(complete)
    const w = render('en', false)
    try {
      const button = w.get('button')
      button.element.focus()
      await flushPromises()
      const box = popup()!
      expect(button.attributes('aria-describedby')).toBe(box.id)
      Object.defineProperties(box, { clientHeight: { value: 300 }, scrollHeight: { value: 700 } })
      await button.trigger('keydown', { key: 'PageDown' })
      expect(box.scrollTop).toBe(300)
      await button.trigger('keydown', { key: 'ArrowUp' })
      expect(box.scrollTop).toBe(260)
      await button.trigger('keydown', { key: 'Tab' })
      expect(popup()).toBeNull()
    } finally { w.unmount() }
  })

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
      for (const value of ['转发首字', '12.380 s', '6.320 s', '51.1%', '242,581 tokens', '3,281 tokens', '39.1 KiB → 145 B', 'gzip / 未压缩', 'HTTP/2 · 复用']) {
        expect(content).toContain(value)
      }
      expect(content).toContain(zh.orangeFirstToken.legacyNote)
      expect(content).not.toContain('本站首字')
      expect(popup()!.querySelectorAll('[aria-hidden=true] > div')).toHaveLength(5)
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
      request_bytes: 10800000, pre_forward_ms: 0, inbound_read_ms: 0, includes_wait: false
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
      for (const key of ['inbound', 'prepare', 'connection', 'write', 'headers', 'output'] as const) {
        expect(content).toContain(zh.orangeFirstToken.explain[key])
      }
      expect(content).toMatch(/上游响应\s*耗时最长/)
      expect(content).toMatch(/转发请求体大小（压缩前）\s*10\.30 MiB/)
      expect(content).not.toMatch(/换号次数|同账号其他在途|上游连接|压缩前 → 发送|压缩耗时/)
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
      const label = Array.from(popup()!.querySelectorAll('dt')).find(dt => dt.textContent === en.orangeFirstToken.requestSize)
      expect(label?.nextElementSibling?.textContent).toBe(expected)
      expect(popup()?.textContent).not.toContain('145 B')
    } finally { w.unmount() }
  })

  it.each([null, 6000])('does not highlight partial or tied timings (headers %s)', async headers => {
    vi.mocked(getMyOrangeFirstToken).mockResolvedValue({
      first_token_ms: 12380, prepare_ms: 180, connection_ms: 0, write_ms: 6000, headers_ms: headers, output_ms: 200,
      request_bytes: null, pre_forward_ms: 10, inbound_read_ms: 10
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
    vi.mocked(getOrangeFirstToken).mockResolvedValue({ ...example, write_ms: 5784, headers_ms: 6514, output_ms: 2, connection_ms: 0,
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
