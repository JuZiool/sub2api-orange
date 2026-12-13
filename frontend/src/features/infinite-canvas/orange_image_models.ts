// Orange 特有：目录、节点设置和提交共用一份能力表。不推断普通对话模型或通配符。
export type CanvasFamily = 'gpt' | 'gemini' | 'banana' | 'nai'

const families = new Map<string, CanvasFamily>([
  ['gemini-3-pro-image-preview', 'gemini'],
  ['gemini-3.1-flash-image-preview', 'gemini'],
  ['gemini-nano-banana-2.1', 'banana'],
  ['gemini-nano-banana-3', 'banana'],
  ['nai-diffusion-5-full', 'nai'],
  ['nai-diffusion-5-curated', 'nai'],
  ['nai-diffusion-furry-3', 'nai']
])

export function canvasFamily(name: string) {
  return /^gpt-image-[\w.-]+$/i.test(name) ? 'gpt' : families.get(name.toLowerCase())
}

export function usesChat(family?: CanvasFamily) {
  return family === 'banana' || family === 'nai'
}

export interface ImageOptions {
  count: number
  size?: string
  ratio?: string
  resolution?: string
  quality?: string
  background?: string
}
