import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { canvasModels, generateImages } from '../orange_gateway'
import { getById } from '@/api/keys'
import type { ApiKey } from '@/types'

vi.mock('@/api/keys', () => ({ getById: vi.fn() }))
const signal = new AbortController().signal
const fakeKey = { id: 12, user_id: 4, key: 'synthetic-key', status: 'active' } as ApiKey
const fetchMock = vi.fn()

beforeEach(() => {
  vi.mocked(getById).mockResolvedValue(fakeKey)
  vi.stubGlobal('fetch', fetchMock)
  fetchMock.mockResolvedValue({ ok: true, json: async () => ({ data: [{ b64_json: 'test' }] }) })
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.resetAllMocks()
})

describe('Orange canvas gateway', () => {
  it('uses the current site and lists only distinct GPT image models', async () => {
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
    expect(images).toEqual(['data:image/png;base64,test'])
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
    await generateImages(4, 12, 'gpt-image-2', '编辑', Array(count).fill(image), { count: 1 }, signal)
    const [url, options] = fetchMock.mock.calls[0]
    expect(url.pathname).toBe('/v1/images/edits')
    expect(options.body.getAll(count > 1 ? 'image[]' : 'image')).toHaveLength(count)
    expect(options.headers.has('Content-Type')).toBe(false)
  })
  it('does not retry a timed out paid request', async () => {
    fetchMock.mockResolvedValueOnce({ ok: false, status: 504 })
    await expect(generateImages(4, 12, 'gpt-image-2', '测试', [], { count: 1 }, signal)).rejects.toThrow(
      '超时'
    )
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })
})
