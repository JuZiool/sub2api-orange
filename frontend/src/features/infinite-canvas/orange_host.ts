// Orange 特有：每次进入都使用新的同源空白文档，随 Vue 视图一起销毁工作台单例。
import type { generateImages } from './orange_gateway'

export interface CanvasHandle {
  select(id: number, model: string): void
  library(): void
  destroy(): void
}
type GatewayArgs = Parameters<typeof generateImages> extends [number, ...infer Rest] ? Rest : never
type Generate = (...args: GatewayArgs) => Promise<string[]>
type CanvasWindow = Window & { orangeMount?: (generate: Generate) => Promise<CanvasHandle> }

function load(asset: HTMLLinkElement | HTMLScriptElement, signal: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    const abort = () => reject(signal.reason)
    signal.addEventListener('abort', abort, { once: true })
    asset.onload = () => {
      signal.removeEventListener('abort', abort)
      resolve()
    }
    asset.onerror = () => {
      signal.removeEventListener('abort', abort)
      reject(new Error('Canvas asset unavailable'))
    }
    asset.ownerDocument.head.append(asset)
  })
}

export async function mountWorkbench(
  frame: HTMLIFrameElement,
  owner: number,
  signal: AbortSignal,
  generate: Generate
): Promise<CanvasHandle> {
  signal.throwIfAborted()
  const doc = frame.contentDocument!
  const view = frame.contentWindow as CanvasWindow
  // 在工作台模块读取本地存储之前设置账号；明文密钥和网关调用仍由父页面管理。
  doc.documentElement.dataset.canvasOwner = String(owner)
  doc.documentElement.lang = document.documentElement.lang
  const style = doc.createElement('link')
  style.rel = 'stylesheet'
  style.href = '/orange-canvas/style.css'
  const script = doc.createElement('script')
  script.type = 'module'
  script.src = '/orange_canvas_frame.js'
  await Promise.all([load(style, signal), load(script, signal)])
  signal.throwIfAborted()
  if (!view.orangeMount) throw new Error('Canvas entry unavailable')
  return view.orangeMount(generate)
}
