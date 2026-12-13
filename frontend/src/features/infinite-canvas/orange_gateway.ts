// Orange 特有：不把面板 JWT 发往网关，也不把明文 Key 放进画布、渠道或持久化状态。
import { getById } from '@/api/keys'
import { canvasFamily, usesChat, type ImageOptions } from './orange_image_models'
import { chatImageBody } from './orange_chat_image'
import { imageResponse } from './orange_image_response'

type Operation = 'models' | 'images/generations' | 'images/edits' | 'chat/completions'

async function request(
  owner: number,
  id: number,
  path: Operation,
  signal: AbortSignal,
  body?: string | FormData
) {
  signal.throwIfAborted()
  const key = await getById(id)
  signal.throwIfAborted()
  if (key.id !== id || key.user_id !== owner || !key.key || key.status !== 'active') {
    throw new Error('密钥不可用，请重新选择')
  }
  const headers = new Headers({ Authorization: `Bearer ${key.key}` })
  headers.set('X-Orange-Canvas', '1')
  if (typeof body === 'string') headers.set('Content-Type', 'application/json')
  const response = await fetch(new URL(`/v1/${path}`, window.location.origin), {
    method: body ? 'POST' : 'GET',
    headers,
    body,
    signal,
    cache: 'no-store',
    credentials: 'omit',
    mode: 'same-origin',
    redirect: 'error'
  })
  if (!response.ok) {
    const reason: Record<number, string> = {
      401: '密钥不可用',
      402: '余额不足',
      403: '密钥无权限或可用额度不足',
      413: '参考图片过大',
      429: '请求过于频繁或并发已满',
      504: '网关超时，请先核对用量再重试'
    }
    throw new Error(
      reason[response.status] || `网关请求失败（${response.status}），请检查模型和图片参数`
    )
  }
  try {
    return (await response.json()) as unknown
  } catch {
    signal.throwIfAborted()
    throw new Error(body ? '网关响应无法解析，请先核对用量再重试' : '网关返回格式异常')
  }
}

export async function canvasModels(owner: number, id: number, signal: AbortSignal) {
  const timeout = AbortSignal.any?.([signal, AbortSignal.timeout(30000)]) ?? signal
  const result = await request(owner, id, 'models', timeout)
  if (!result || typeof result !== 'object' || !('data' in result) || !Array.isArray(result.data))
    throw new Error('网关返回格式异常')
  const names = new Map<string, string>()
  for (const row of result.data) {
    const name = row?.id
    if (typeof name === 'string' && canvasFamily(name) && !names.has(name.toLowerCase()))
      names.set(name.toLowerCase(), name)
  }
  return [...names.values()]
}

export async function generateImages(
  owner: number,
  id: number,
  model: string,
  prompt: string,
  files: Blob[],
  options: ImageOptions,
  signal: AbortSignal
) {
  signal.throwIfAborted()
  const family = canvasFamily(model)
  if (!family) throw new Error('画布不支持该模型')
  if (family !== 'gpt' && options.count !== 1) throw new Error('该模型仅支持单张生成')
  if (usesChat(family)) {
    const body = await chatImageBody(model, prompt, files, options, signal, family === 'banana')
    const result = await request(owner, id, 'chat/completions', signal, body)
    return imageResponse(result, true, signal)
  }
  const fields: Record<string, string> = { model, prompt, n: String(options.count) }
  if (options.size) fields.size = options.size
  if (family === 'gpt') {
    fields.output_format = 'png'
    if (options.quality && options.quality !== 'auto') fields.quality = options.quality
    if (options.background === 'transparent') fields.background = 'transparent'
  }
  let body: FormData | string
  if (files.length) {
    const form = new FormData()
    for (const [name, value] of Object.entries(fields)) form.set(name, value)
    for (const file of files) {
      const ext = file.type === 'image/jpeg' ? 'jpg' : file.type === 'image/webp' ? 'webp' : 'png'
      form.append(files.length > 1 ? 'image[]' : 'image', file, `reference.${ext}`)
    }
    body = form
  } else {
    body = JSON.stringify({ ...fields, n: options.count })
  }
  const data = await request(
    owner,
    id,
    files.length ? 'images/edits' : 'images/generations',
    signal,
    body
  )
  return imageResponse(data, false, signal)
}
