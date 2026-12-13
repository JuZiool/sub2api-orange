// Orange 特有：统一处理 Images 与 Chat 返回；不执行 HTML，也不把普通对话中的链接当成图片。
const maxBytes = 32 * 1024 * 1024
const missing = '未收到可用图片，请先核对用量再重试'

export function readDataUrl(blob: Blob, signal: AbortSignal): Promise<string> {
  signal.throwIfAborted()
  if (!blob.size || blob.size > maxBytes) throw new Error('图片为空或超过 32 MB')
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    const abort = () => reader.abort()
    signal.addEventListener('abort', abort, { once: true })
    reader.onloadend = () => {
      signal.removeEventListener('abort', abort)
      if (signal.aborted) reject(signal.reason)
      else if (typeof reader.result === 'string') resolve(reader.result)
      else reject(new Error('图片读取失败'))
    }
    reader.readAsDataURL(blob)
  })
}

function record(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === 'object'
}

function inlineImage(value: string) {
  const data = value.replace(/^data:image\/(?:png|jpe?g|webp|gif);base64,/i, '')
  if (
    !data ||
    data.length % 4 === 1 ||
    data.length > Math.ceil(maxBytes / 3) * 4 ||
    !/^[a-zA-Z0-9+/]+={0,2}$/.test(data)
  )
    throw new Error(missing)
  // 兼容缺少 MIME 或被兼容服务统一标成 PNG 的 JPEG / WebP。
  let type: string
  if (data.startsWith('iVBORw0KGgo')) type = 'png'
  else if (data.startsWith('/9j/')) type = 'jpeg'
  else if (data.startsWith('R0lGOD')) type = 'gif'
  else if (
    data.length >= 16 &&
    data.startsWith('UklGR') &&
    atob(data.slice(0, 16)).slice(8) === 'WEBP'
  )
    type = 'webp'
  else throw new Error(missing)
  return `data:image/${type};base64,${data}`
}

async function imageData(value: string, signal: AbortSignal) {
  signal.throwIfAborted()
  if (!/^https:\/\//i.test(value)) return inlineImage(value)
  const url = new URL(value)
  if (url.username || url.password) throw new Error(missing)
  // 保留原有临时图片下载能力。只用匿名 HTTPS，不跟随跳转、不携带密钥。
  const result = await fetch(url, {
    credentials: 'omit',
    redirect: 'error',
    referrerPolicy: 'no-referrer',
    signal
  })
  if (
    !result.ok ||
    Number(result.headers.get('content-length')) > maxBytes ||
    !/^image\/(png|jpeg|webp|gif)(;|$)/i.test(result.headers.get('content-type') || '')
  )
    throw new Error('图片下载失败，请先核对用量再重试')
  return inlineImage(await readDataUrl(await result.blob(), signal))
}

function chatImages(choices: unknown[]) {
  const urls = new Set<string>()
  function text(value: string) {
    const content = value.trim()
    if (/^(?:data:image\/|iVBORw0KGgo|\/9j\/|R0lGOD|UklGR)/i.test(content)) urls.add(content)
    for (const match of content.matchAll(
      /!\[[^\]\n]*\]\(\s*<?((?:https:\/\/|data:image\/)[^\s)>]+)>?(?:\s+"[^"\n]*")?\s*\)/gi
    ))
      urls.add(match[1])
  }
  for (const choice of choices) {
    if (!record(choice) || !record(choice.message)) continue
    const message = choice.message
    if (
      message.refusal ||
      choice.finish_reason === 'length' ||
      choice.finish_reason === 'content_filter'
    )
      throw new Error('生成被拒绝或截断，请先核对用量再重试')
    for (const list of [message.images, message.content]) {
      if (!Array.isArray(list)) continue
      for (const part of list) {
        if (typeof part === 'string' && list === message.images) urls.add(part)
        if (!record(part)) continue
        const url = record(part.image_url) ? part.image_url.url : part.image_url
        if (typeof url === 'string') urls.add(url)
        if (typeof part.b64_json === 'string') urls.add(part.b64_json)
        if (typeof part.text === 'string') text(part.text)
      }
    }
    if (typeof message.content === 'string') text(message.content)
  }
  return [...urls]
}

export async function imageResponse(result: unknown, chat: boolean, signal: AbortSignal) {
  if (!record(result) || result.error) throw new Error(missing)
  let values: string[] = []
  if (chat && Array.isArray(result.choices)) values = chatImages(result.choices)
  else if (Array.isArray(result.data)) {
    for (const row of result.data) {
      if (!record(row)) throw new Error(missing)
      const value = row.b64_json || row.url
      if (typeof value !== 'string') throw new Error(missing)
      values.push(value)
    }
  }
  if (!values.length || values.length > 15) throw new Error(missing)
  // 工作台按单张任务取第一个结果，避免额外下载对话里未使用的图片。
  return Promise.all((chat ? values.slice(0, 1) : values).map((value) => imageData(value, signal)))
}
