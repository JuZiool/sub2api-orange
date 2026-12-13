// Orange 特有：React 工作台持有进程级存储单例，切换账号及二次进入时使用全新文档。
import type { generateImages } from './orange_gateway'

export interface CanvasHandle {
  select(id: number, model: string): void
  library(): void
  destroy(): void
}
type GatewayArgs = Parameters<typeof generateImages> extends [number, ...infer Rest] ? Rest : never
type Generate = (...args: GatewayArgs) => Promise<string[]>
let started = false

export async function mountWorkbench(
  root: HTMLElement,
  owner: number,
  signal: AbortSignal,
  generate: Generate
): Promise<CanvasHandle> {
  if (started) {
    window.location.reload()
    throw new Error('Restarting canvas')
  }
  started = true
  const html = document.documentElement
  const dark = html.classList.contains('dark')
  const scheme = html.style.colorScheme
  html.dataset.canvasOwner = String(owner)
  const style = document.createElement('link')
  style.rel = 'stylesheet'
  style.href = '/orange-canvas/style.css'
  const ready = new Promise<void>((resolve, reject) => {
    style.onload = () => resolve()
    style.onerror = reject
  })
  document.head.appendChild(style)
  // 主站 Tailwind 3 的全局 transform 会覆盖工作台 Tailwind 4 位移，离开时原样恢复。
  const panelStyles = Array.from(document.styleSheets).filter(
    (sheet) =>
      !sheet.disabled &&
      ((sheet.href && /\/assets\/index-[\w-]+\.css$/.test(sheet.href)) ||
        (sheet.ownerNode instanceof HTMLElement &&
          sheet.ownerNode.dataset.viteDevId?.endsWith('/src/style.css')))
  )
  const restore = () => {
    for (const sheet of panelStyles) sheet.disabled = false
    style.remove()
    delete html.dataset.canvasOwner
    html.classList.toggle('dark', dark)
    html.style.colorScheme = scheme
  }
  try {
    const url = '/orange-canvas/workbench.js'
    const [workbench] = await Promise.all([import(/* @vite-ignore */ url), ready])
    signal.throwIfAborted()
    for (const sheet of panelStyles) sheet.disabled = true
    const handle: CanvasHandle = await workbench.mount(root, generate)
    return {
      ...handle,
      destroy() {
        handle.destroy()
        restore()
      }
    }
  } catch (error) {
    restore()
    throw error
  }
}
