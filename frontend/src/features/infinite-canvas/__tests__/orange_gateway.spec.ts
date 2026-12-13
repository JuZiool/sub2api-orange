import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { canvasModels, generateImages } from '../orange_gateway'
import { getById } from '@/api/keys'
import type { ApiKey } from '@/types'

vi.mock('@/api/keys', () => ({ getById: vi.fn() }))
const png =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII='
const imageUrl = 'data:image/png;base64,' + png
const signal = new AbortController().signal
const fakeKey = { id: 12, user_id: 4, key: 'synthetic-key', status: 'active' } as ApiKey
const fetchMock = vi.fn()

beforeEach(() => {
  vi.mocked(getById).mockResolvedValue(fakeKey)
  vi.stubGlobal('fetch', fetchMock)
  fetchMock.mockResolvedValue({ ok: true, json: async () => ({ data: [{ b64_json: png }] }) })
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetAllMocks()
})

describe('Orange canvas gateway', () => {
  it('uses the current site and lists distinct supported image models', async () => {
    fetchMock.mockResolvedValueOnce({
      ok: true,
      json: async () => ({
        data: [
          { id: 'gpt-5' },
          { id: 'gpt-image-2' },
          { id: 'gpt-image-2' },
          { id: 'gpt-image-*' },
          { id: 'gemini-image' }
        ]
      })
    })
    expect(await canvasModels(4, 12, signal)).toEqual(['gpt-image-2'])
    const [url, options] = fetchMock.mock.calls[0]
    expect(String(url)).toBe(`${location.origin}/v1/models`)
    expect(options.headers.get('Authorization')).toBe('Bearer synthetic-key')
    expect(options).toMatchObject({ mode: 'same-origin', redirect: 'error', credentials: 'omit' })
  })
  it('does not forward another user’s secret or a stale selection', async () => {
    await expect(canvasModels(5, 12, signal)).rejects.toThrow()
    await expect(canvasModels(4, 13, signal)).rejects.toThrow()
    const controller = new AbortController()
    controller.abort()
    await expect(canvasModels(4, 12, controller.signal)).rejects.toThrow()
    expect(fetchMock).not.toHaveBeenCalled()
  })
  it('sends JSON for generation and never serializes the key in the payload', async () => {
    const images = await generateImages(
      4,
      12,
      'gpt-image-2',
      '测试',
      [],
      { count: 1, size: '1024x1024' },
      signal
    )
    expect(images).toEqual([imageUrl])
    const [url, options] = fetchMock.mock.calls[0]
    expect(url.pathname).toBe('/v1/images/generations')
    expect(JSON.parse(options.body)).toMatchObject({
      model: 'gpt-image-2',
      n: 1,
      prompt: '测试',
      size: '1024x1024'
    })
    expect(options.body).not.toContain(fakeKey.key)
  })
  it.each([1, 2])('uses multipart edits for %i reference(s)', async (count) => {
    const image = new Blob(['image'], { type: 'image/png' })
    await generateImages(
      4,
      12,
      'gpt-image-2',
      '编辑',
      Array(count).fill(image),
      { count: 1 },
      signal
    )
    const [url, options] = fetchMock.mock.calls[0]
    expect(url.pathname).toBe('/v1/images/edits')
    expect(options.body.getAll(count > 1 ? 'image[]' : 'image')).toHaveLength(count)
    expect(options.headers.has('Content-Type')).toBe(false)
  })
  it('does not retry a timed out paid request', async () => {
    fetchMock.mockResolvedValueOnce({ ok: false, status: 504 })
    await expect(
      generateImages(4, 12, 'gpt-image-2', '测试', [], { count: 1 }, signal)
    ).rejects.toThrow('超时')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})

const previews = ['gemini-3-pro-image-preview', 'gemini-3.1-flash-image-preview']
const banana = ['gemini-nano-banana-2.1', 'gemini-nano-banana-3']
const nai = ['nai-diffusion-5-curated', 'nai-diffusion-5-full', 'nai-diffusion-furry-3']
const draw = (name: string, files: Blob[] = [], count = 1) =>
  generateImages(
    4,
    12,
    name,
    '测试',
    files,
    {
      count,
      quality: 'high',
      background: 'transparent',
      size: '1536x864',
      ratio: '16:9',
      resolution: '1K'
    },
    signal
  )
function chat(message: unknown, finish_reason = 'stop') {
  fetchMock.mockResolvedValueOnce({
    ok: true,
    json: async () => ({ choices: [{ message, finish_reason }] })
  })
}

describe('Orange multi-model canvas', () => {
  it('uses the key catalogue without inventing aliases or text models', async () => {
    const names = [...nai, ...previews, ...banana, 'gpt-image-2.6-flare']
    const ids = [
      ...names,
      nai[0].toUpperCase(),
      'gemini-nano-banana-*',
      'nai-diffusion-5-full-x',
      'gemini-4',
      'chat-image'
    ]
    fetchMock.mockResolvedValueOnce({
      ok: true,
      json: async () => ({ data: ids.map((id) => ({ id })) })
    })
    expect(await canvasModels(4, 12, signal)).toEqual(names)
  })
  it.each(previews)('uses Images for %s without copying GPT options', async (model) => {
    await draw(model)
    const [url, options] = fetchMock.mock.calls[0]
    expect(url.pathname).toBe('/v1/images/generations')
    expect(JSON.parse(options.body)).toEqual({ model, prompt: '测试', n: 1, size: '1536x864' })
    await draw(model, [new Blob(['test'], { type: 'image/jpeg' })])
    const [edit, request] = fetchMock.mock.calls[1]
    expect(edit.pathname).toBe('/v1/images/edits')
    expect(request.body.get('image').type).toBe('image/jpeg')
    expect(request.body.get('quality')).toBeNull()
    expect(request.body.get('output_format')).toBeNull()
  })
  it.each(nai)('sends one non-streaming request for %s and parses Markdown', async (model) => {
    chat({ content: `完成！\n![result](${imageUrl})` })
    expect(await draw(model)).toEqual([imageUrl])
    expect(fetchMock).toHaveBeenCalledTimes(1)
    const [url, request] = fetchMock.mock.calls[0]
    expect(url.href).toBe(location.origin + '/v1/chat/completions')
    expect(request.headers.get('X-Orange-Canvas')).toBe('1')
    expect(JSON.parse(request.body)).toEqual({
      model,
      stream: false,
      messages: [{ role: 'user', content: '测试' }]
    })
  })
  it.each(banana)('passes normalized settings and reference images to %s', async (model) => {
    const part = { type: 'image_url', image_url: { url: imageUrl } }
    chat({ images: [part], content: [part] })
    expect(await draw(model, [new Blob(['abc'], { type: 'image/png' })])).toEqual([imageUrl])
    const body = JSON.parse(fetchMock.mock.calls[0][1].body)
    expect(body.image_config).toEqual({ aspect_ratio: '16:9', image_size: '1K' })
    expect(body.messages[0].content[1].image_url.url).toBe('data:image/png;base64,YWJj')
    expect(body).not.toHaveProperty('quality')
    expect(body).not.toHaveProperty('background')
  })
  it('keeps GPT settings and detects actual image type', async () => {
    fetchMock.mockResolvedValueOnce({
      ok: true,
      json: async () => ({ data: [{ b64_json: '/9j/AA==' }] })
    })
    expect(await draw('gpt-image-2')).toEqual(['data:image/jpeg;base64,/9j/AA=='])
    expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toMatchObject({
      output_format: 'png',
      background: 'transparent',
      quality: 'high'
    })
  })
  it('downloads a structured HTTPS image without credentials or redirects', async () => {
    chat({ content: [{ type: 'image_url', image_url: { url: 'https://img.example.test/p.png' } }] })
    fetchMock.mockResolvedValueOnce({
      ok: true,
      headers: new Headers({ 'content-type': 'image/png' }),
      blob: async () =>
        new Blob([Uint8Array.from(atob(png), (ch) => ch.charCodeAt(0))], { type: 'image/png' })
    })
    expect(await draw(nai[0])).toEqual([imageUrl])
    const download = fetchMock.mock.calls[1][1]
    expect(download).toMatchObject({
      credentials: 'omit',
      redirect: 'error',
      referrerPolicy: 'no-referrer'
    })
    expect(download.headers).toBeUndefined()
  })
  it.each([
    [{ content: 'https://img.example.test/plain-link' }, 'stop'],
    [{ content: '![x](http://example.test/not-secure)' }, 'stop'],
    [{ content: imageUrl, refusal: 'no' }, 'stop'],
    [{ content: imageUrl }, 'length'],
    [{ content: imageUrl }, 'content_filter'],
    [{ content: 'data:image/svg+xml;base64,SGVsbG8=' }, 'stop']
  ] as const)('does not fetch or resubmit rejected results (%#)', async (message, reason) => {
    chat(message, reason)
    await expect(draw(nai[0])).rejects.toThrow('核对用量')
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
  it('rejects unsupported models and non-GPT batches before fetching the key', async () => {
    await expect(draw('text-model')).rejects.toThrow('不支持')
    await expect(draw(nai[0], [], 2)).rejects.toThrow('单张')
    expect(getById).not.toHaveBeenCalled()
    expect(fetchMock).not.toHaveBeenCalled()
  })
})
