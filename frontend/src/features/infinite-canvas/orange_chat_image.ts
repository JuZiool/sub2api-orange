// Orange 特有：只构造非流式 Chat 绘图请求；不尝试其他协议或重发付费请求。
import type { ImageOptions } from './orange_image_models'
import { readDataUrl } from './orange_image_response'

export async function chatImageBody(
  model: string,
  prompt: string,
  files: Blob[],
  options: ImageOptions,
  signal: AbortSignal,
  banana: boolean
) {
  if (files.some((file) => !/^image\/(png|jpeg|webp)$/.test(file.type)))
    throw new Error('请使用 PNG、JPEG 或 WebP 参考图')
  const images = await Promise.all(
    files.map(async (file) => ({
      type: 'image_url',
      image_url: { url: await readDataUrl(file, signal) }
    }))
  )
  const content = images.length ? [{ type: 'text', text: prompt }, ...images] : prompt
  // 不把 GPT 专有字段发给 Chat。Nai 不假定支持原生参数；Banana 沿用兼容版的图像选项。
  const config = {
    ...(options.ratio && { aspect_ratio: options.ratio }),
    ...(options.resolution && { image_size: options.resolution })
  }
  return JSON.stringify({
    model,
    stream: false,
    messages: [{ role: 'user', content }],
    ...(banana && { modalities: ['text', 'image'] }),
    ...(banana && Object.keys(config).length && { image_config: config })
  })
}
