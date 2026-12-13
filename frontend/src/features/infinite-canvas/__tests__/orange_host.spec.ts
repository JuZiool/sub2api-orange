import { afterEach, describe, expect, it, vi } from 'vitest'
import { mountWorkbench } from '../orange_host'

function start(owner: number) {
  const frame = document.createElement('iframe')
  document.body.append(frame)
  const controller = new AbortController()
  const generate = vi.fn()
  const mount = vi.fn().mockResolvedValue({ destroy: vi.fn() })
  Object.assign(frame.contentWindow!, { orangeMount: mount })
  const ready = mountWorkbench(frame, owner, controller.signal, generate)
  const doc = frame.contentDocument!
  const loaded = () => {
    doc.querySelector('link')!.dispatchEvent(new Event('load'))
    doc.querySelector('script')!.dispatchEvent(new Event('load'))
  }
  return { frame, controller, generate, mount, ready, doc, loaded }
}

afterEach(() => document.querySelectorAll('iframe').forEach((frame) => frame.remove()))

describe('Orange canvas host', () => {
  it('loads only in the child document and supports a fresh mount after navigation', async () => {
    for (const owner of [13, 22]) {
      const { frame, ready, doc, loaded, mount, generate } = start(owner)
      expect(doc.documentElement.dataset.canvasOwner).toBe(String(owner))
      expect(doc.querySelector('script[type="module"]')?.getAttribute('src')).toBe(
        '/orange_canvas_frame.js'
      )
      expect(document.documentElement.dataset.canvasOwner).toBeUndefined()
      expect(document.querySelector('link[href="/orange-canvas/style.css"]')).toBeNull()
      expect(mount).not.toHaveBeenCalled()
      loaded()
      const handle = await ready
      expect(mount).toHaveBeenCalledWith(generate)
      handle.destroy()
      frame.remove()
    }
  })

  it('does not start a workbench after leaving during asset loading', async () => {
    const { controller, ready, loaded, mount } = start(13)
    controller.abort()
    loaded()
    await expect(ready).rejects.toMatchObject({ name: 'AbortError' })
    expect(mount).not.toHaveBeenCalled()
  })
})
