import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import type { Account } from '@/types'
import zh from '@/i18n/locales/zh/orangeUpstreamCompression'
import CompressionPanel from '../CompressionPanel.vue'
import StreamUploadControls from '../StreamUploadControls.vue'
import { summarize } from '../types'

const api = vi.hoisted(() => ({ read: vi.fn(), test: vi.fn(), apply: vi.fn(), stats: vi.fn() }))
vi.mock('@/api/orange', () => ({ compressionAPI: () => api }))

const account = { id: 5, platform: 'openai', type: 'apikey', proxy_id: null } as Account
function panel(a = account) {
  return mount(CompressionPanel, {
    props: { account: a, selectedModel: 'test-text' },
    global: { plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh } })] }
  })
}
const policy = { version: 0, mode: 'inherit', results: { zstd: {}, gzip: {} } }
afterEach(() => vi.resetAllMocks())

describe('upstream compression', () => {
  it('computes weighted traffic savings and excludes incomplete samples', () => {
    expect(summarize([
      { encoding: 'zstd', count: 1, raw: 2048, sent: 768 },
      { encoding: 'identity', count: 1, raw: 3072, sent: 3072 },
      { encoding: 'excluded', count: 1, raw: 65536, sent: 20 }
    ])).toEqual({ raw: 5120, sent: 3840, saved: 1280, percent: '25.0%', valid: 2, compressed: 1, excluded: 1 })
    expect(summarize([]).percent).toBe('—')
    expect(summarize([{ encoding: 'zstd', count: 1, raw: 100000, sent: 99999 }]).percent).toBe('<0.1%')
  })

  it('does not mount on OAuth or unsupported protocols', () => {
    for (const a of [{ ...account, type: 'oauth' }, { ...account, platform: 'gemini' }]) {
      const w = panel(a as Account)
      expect(w.find('details').exists()).toBe(false)
      w.unmount()
    }
  })

  it('blocks a test when the edited URL is unsaved', async () => {
    const w = panel()
    await w.setProps({ baseUrl: 'https://changed.example.test' })
    w.get('details').element.open = true
    await w.get('details').trigger('toggle')
    expect(w.text()).toContain('请先保存账号')
    expect(api.read).not.toHaveBeenCalled()
    w.unmount()
  })

  it.each(['auto', 'zstd', 'gzip'])('applies %s with no model, no test and no fabricated pass', async (mode) => {
    api.read.mockResolvedValue({ policy })
    const codec = mode === 'gzip' ? 'gzip' : 'zstd'
    api.apply.mockResolvedValue({ policy: { ...policy, version: 1, mode, results: { ...policy.results, [codec]: { enabled: true } } } })
    const w = panel()
    await w.setProps({ selectedModel: '' })
    w.get('details').element.open = true
    await w.get('details').trigger('toggle')
    await flushPromises()
    expect(w.get('details details').element.open).toBe(false)
    expect(w.get('input').element.value).toBe('')
    expect(w.get(`option[value=${mode}]`).attributes('disabled')).toBeUndefined()
    await w.get('select[aria-label="压缩策略"]').setValue(mode)
    await w.get('button.btn-primary').trigger('click')
    await flushPromises()
    expect(api.test).not.toHaveBeenCalled()
    expect(api.apply).toHaveBeenCalledWith('responses', mode, 0, expect.any(AbortSignal))
    expect(w.text()).toContain('未测试 · 已启用')
    w.unmount()
  })

  it('keeps rejected codecs blocked while allowing an untested alternative', async () => {
    api.read.mockResolvedValue({ policy: { ...policy, results: { zstd: { result: 'rejected', rejected: true }, gzip: {} } } })
    const w = panel()
    w.get('details').element.open = true
    await w.get('details').trigger('toggle')
    await flushPromises()
    expect(w.get('option[value=zstd]').attributes('disabled')).toBeDefined()
    expect(w.get('option[value=gzip]').attributes('disabled')).toBeUndefined()
    expect(w.get('option[value=auto]').attributes('disabled')).toBeUndefined()
    expect(w.text()).toContain('明确拒绝的算法')
    w.unmount()
  })

  it('only tests on demand and applies a server-approved result separately', async () => {
    api.read.mockResolvedValue({ policy })
    const tested = { ...policy, version: 1, results: { zstd: { result: 'passed' }, gzip: {} } }
    api.test.mockResolvedValue({ policy: tested, attempts: [{ encoding: 'zstd', raw: 245, sent: 149, result: 'passed' }] })
    api.apply.mockResolvedValue({ policy: { ...tested, version: 2, mode: 'auto' } })
    api.stats.mockResolvedValue([{ encoding: 'zstd', count: 1, raw: 1024, sent: 512 }])
    const w = panel()
    const click = (label: string) => w.findAll('button').find(b => b.text() === label)!.trigger('click')
    expect(api.read).not.toHaveBeenCalled()
    w.get('details').element.open = true
    await w.get('details').trigger('toggle')
    await flushPromises()
    expect(api.read).toHaveBeenCalledWith('responses', expect.any(AbortSignal))
    expect(w.get('option[value=zstd]').attributes('disabled')).toBeUndefined()
    expect(api.test).not.toHaveBeenCalled()
    w.get('details details').element.open = true
    await w.get('details details').trigger('toggle')
    await click('快速测试')
    await flushPromises()
    expect(api.test).toHaveBeenCalledWith('responses', 'auto', 0, 'test-text', expect.any(AbortSignal))
    expect(w.text()).toContain('245 B → 149 B')
    expect(api.apply).not.toHaveBeenCalled()
    await click('应用策略')
    await flushPromises()
    expect(api.apply).toHaveBeenCalledWith('responses', 'auto', 1, expect.any(AbortSignal))
    await click('近 7 天')
    await flushPromises()
    expect(api.stats).toHaveBeenCalledWith(168, expect.any(AbortSignal))
    expect(w.text()).toContain('50.0%')
    w.unmount()
  })
})

describe('streaming request uploads', () => {
  const active = {
    version: 7, mode: 'auto', active_coding: 'gzip',
    results: { zstd: { enabled: false }, gzip: { enabled: true, result: 'passed' } }
  }
  const granted = { ...active, version: 8, results: { ...active.results, gzip: { ...active.results.gzip, stream: true } } }
  const streamAttempt = { encoding: 'gzip', raw: 260, sent: 149, result: 'passed', stream: true }

  async function open(current: object, a = account) {
    api.read.mockResolvedValue({ policy: current })
    const w = panel(a)
    w.get('details').element.open = true
    await w.get('details').trigger('toggle')
    await flushPromises()
    return w
  }

  it.each([
    { ...active, active_coding: undefined }, { ...active, active_coding: 'identity' },
    { ...active, stale: true }, { ...active, mode: 'off' }, { ...active, mode: 'inherit' },
    { ...active, active_coding: 'zstd' }
  ])('does not offer a probe for unknown, inactive or stale policies: %j', async (p) => {
    const w = await open(p)
    expect(w.text()).not.toContain('验证并启用流式上传')
    expect(w.text()).not.toContain('直接启用流式上传')
    expect(api.test).not.toHaveBeenCalled()
    w.unmount()
  })

  it('directly enables the applied codec without a model, probe or fake pass', async () => {
    const untested = { ...active, results: { ...active.results, gzip: { enabled: true } } }
    const w = await open(untested)
    await w.setProps({ selectedModel: '' })
    const controls = w.getComponent(StreamUploadControls)
    const selector = w.get('select[aria-label="压缩策略"]')
    await selector.setValue('zstd')
    const direct = controls.get('button')
    expect(direct.text()).toBe('直接启用流式上传')
    expect(controls.text()).toContain('无需填写模型，不发送测试请求')
    const optional = controls.get<HTMLDetailsElement>('details > details')
    expect(optional.element.open).toBe(false)
    expect(optional.get('button').element.disabled).toBe(true)
    await w.setProps({ disabled: true })
    expect(direct.element.disabled).toBe(true)
    await w.setProps({ disabled: false })
    expect(direct.element.disabled).toBe(false)
    api.apply.mockResolvedValue({ policy: { ...untested, version: 8, results: { ...untested.results, gzip: { enabled: true, stream: true } } } })
    await direct.trigger('click')
    await flushPromises()
    expect(api.apply).toHaveBeenCalledTimes(1)
    expect(api.apply).toHaveBeenCalledWith('responses', 'stream', 7, expect.any(AbortSignal))
    expect(api.test).not.toHaveBeenCalled()
    expect(w.get('[role=status]').text()).toBe('已启用流式上传，未发送测试请求。')
    expect(controls.text()).toContain('本接口已启用：Gzip')
    expect(controls.text()).not.toContain('已验证')
    expect(w.text()).not.toContain('验证通过')
    expect((selector.element as HTMLSelectElement).value).toBe('zstd')
    w.unmount()
  })

  it('never falls back to a paid probe if saving the direct setting fails', async () => {
    const w = await open(active)
    api.apply.mockRejectedValue(new Error('conflict'))
    await w.getComponent(StreamUploadControls).get('button').trigger('click')
    await flushPromises()
    expect(api.test).not.toHaveBeenCalled()
    expect(w.get('[role=status]').text()).toContain('操作失败')
    expect(w.text()).toContain('Gzip · 未启用')
    w.unmount()
  })

  it('verifies the applied codec exactly once, without changing the selected compression mode', async () => {
    const w = await open(active, { ...account, platform: 'anthropic' })
    const controls = w.getComponent(StreamUploadControls)
    const selector = w.get('select[aria-label="压缩策略"]')
    expect(selector.findAll('option').map(o => o.element.value)).toEqual(['inherit', 'off', 'auto', 'zstd', 'gzip'])
    await selector.setValue('zstd')
    expect(controls.text()).toContain('Gzip · 未启用')
    expect(controls.text()).toContain('4 MiB')
    expect(controls.text()).toContain('1 次短文本请求，可能产生费用')
    expect(api.test).not.toHaveBeenCalled()
    const optional = controls.get<HTMLDetailsElement>('details > details')
    optional.element.open = true
    const verify = optional.get('button')
    await controls.get('input').setValue('  ')
    expect(verify.element.disabled).toBe(true)
    await controls.get('input').setValue('  claude-text  ')
    await w.setProps({ disabled: true })
    expect(verify.element.disabled).toBe(true)
    await w.setProps({ disabled: false })
    api.test.mockResolvedValue({ policy: granted, attempts: [streamAttempt] })
    await verify.trigger('click')
    await flushPromises()
    expect(api.test).toHaveBeenCalledTimes(1)
    expect(api.test).toHaveBeenCalledWith('messages', 'stream', 7, 'claude-text', expect.any(AbortSignal))
    expect(api.apply).not.toHaveBeenCalled()
    expect(w.get('[role=status]').text()).toBe('验证通过，已启用流式上传。')
    expect(controls.text()).toContain('Gzip · 已启用')
    expect(controls.text()).not.toContain('验证并启用流式上传')
    expect(w.get('details details').text()).not.toContain('260 B')
    expect(controls.text()).toContain('260 B → 149 B')
    expect((selector.element as HTMLSelectElement).value).toBe('zstd')
    w.unmount()
  })

  it('stays buffered when only ordinary compression has passed', async () => {
    const w = await open(active)
    api.test.mockResolvedValue({ policy: active, attempts: [{ ...streamAttempt, result: 'rejected', status: 411 }] })
    await w.getComponent(StreamUploadControls).get('details > details button').trigger('click')
    await flushPromises()
    expect(w.get('[role=status]').text()).toContain('仍使用定长上传')
    expect(w.getComponent(StreamUploadControls).text()).toContain('明确拒绝 411')
    expect(w.text()).toContain('Gzip · 未启用')
    expect(api.apply).not.toHaveBeenCalled()
    w.unmount()
  })

  it('revokes all stream grants without a model, another probe or an ordinary policy change', async () => {
    const both = { ...granted, results: { ...granted.results, zstd: { enabled: true, stream: true } } }
    const w = await open(both)
    const controls = w.getComponent(StreamUploadControls)
    expect(controls.text()).toContain('本接口已启用：Zstd / Gzip')
    await w.setProps({ selectedModel: '' })
    api.apply.mockResolvedValue({ policy: { ...active, version: 9 } })
    await controls.get('button').trigger('click')
    await flushPromises()
    expect(api.apply).toHaveBeenCalledWith('responses', 'buffered', 8, expect.any(AbortSignal))
    expect(api.test).not.toHaveBeenCalled()
    expect(w.get('[role=status]').text()).toContain('压缩策略不变')
    expect(controls.text()).toContain('Gzip · 未启用')
    expect(controls.text()).not.toContain('停用本接口')
    w.unmount()
  })

  it('ignores a late grant after cancellation', async () => {
    const w = await open(active)
    let complete!: (report: object) => void
    api.test.mockReturnValue(new Promise(resolve => { complete = resolve }))
    const controls = w.getComponent(StreamUploadControls)
    await controls.get('details > details button').trigger('click')
    expect(controls.get('button').element.disabled).toBe(true)
    await controls.findAll('button').find(b => b.text() === '停止')!.trigger('click')
    expect(api.test.mock.calls[0][4].aborted).toBe(true)
    complete({ policy: granted, attempts: [streamAttempt] })
    await flushPromises()
    expect(controls.text()).toContain('Gzip · 未启用')
    expect(w.text()).not.toContain('已启用流式上传')
    w.unmount()
  })
})
