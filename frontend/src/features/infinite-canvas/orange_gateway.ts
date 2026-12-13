// Orange 特有：不把面板 JWT 发往网关，也不把明文 Key 放进画布、渠道或持久化状态。
import { getById } from '@/api/keys'

interface ImageOptions {
  count: number
  size?: string
  quality?: string
  background?: string
}

type Operation = 'models' | 'images/generations' | 'images/edits'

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
  const result = await response.json()
  if (!Array.isArray(result?.data)) throw new Error('网关返回格式异常')
  return result.data as { id?: string; b64_json?: string; url?: string }[]
}

export async function canvasModels(owner: number, id: number, signal: AbortSignal) {
  const timeout = AbortSignal.any?.([signal, AbortSignal.timeout(30000)]) ?? signal
  const data = await request(owner, id, 'models', timeout)
  // 与 service.IsGPTImageGenerationModel 同口径，不把文本、通配符或原生 Gemini 协议混入 Images。
  return [
    ...new Set(
      data.flatMap(({ id }) => (typeof id === 'string' && /^gpt-image-[\w.-]+$/i.test(id) ? [id] : []))
    )
  ]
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
  const fields: Record<string, string> = {
    model,
    prompt,
    n: String(options.count),
    output_format: 'png'
  }
  if (options.size) fields.size = options.size
  if (options.quality && options.quality !== 'auto') fields.quality = options.quality
  if (options.background === 'transparent') fields.background = 'transparent'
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
  if (!data.length) throw new Error('网关没有返回图片')
  return Promise.all(
    data.map(async ({ b64_json, url }) => {
      if (b64_json) return `data:image/png;base64,${b64_json}`
      if (url && /^data:image\/(?:png|jpeg|webp);base64,/.test(url)) return url
      if (!url || !url.startsWith('https://')) throw new Error('未收到有效的图片数据')
      // 部分网关只返回临时图片地址，单独下载，不转发任何密钥或 Cookie。
      const result = await fetch(url, {
        credentials: 'omit',
        redirect: 'error',
        referrerPolicy: 'no-referrer',
        signal
      })
      const blob = await result.blob()
      if (!result.ok || !/^image\/(png|jpeg|webp)$/.test(blob.type)) throw new Error('图片下载失败')
      return new Promise<string>((resolve, reject) => {
        const reader = new FileReader()
        reader.onload = () => resolve(String(reader.result))
        reader.onerror = () => reject(new Error('读取图片失败'))
        reader.readAsDataURL(blob)
      })
    })
  )
}
