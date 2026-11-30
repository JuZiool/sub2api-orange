import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  ORANGE_THEME_ROOT_CLASS,
  ORANGE_THEME_STORAGE_KEY,
  applyOrangeTheme,
  readOrangeTheme,
  setOrangeTheme,
  toggleOrangeTheme
} from '../index'

describe('Orange 图纸风主题开关', () => {
  beforeEach(() => {
    localStorage.clear()
    document.documentElement.className = ''
  })

  afterEach(() => {
    vi.restoreAllMocks()
    localStorage.clear()
    document.documentElement.className = ''
  })

  it('未设置时默认启用图纸风并挂上根 class', () => {
    expect(readOrangeTheme()).toBe('blueprint')

    expect(applyOrangeTheme()).toBe('blueprint')
    expect(document.documentElement.classList.contains(ORANGE_THEME_ROOT_CLASS)).toBe(true)
  })

  it('localStorage 记录 classic 时回到上游外观', () => {
    localStorage.setItem(ORANGE_THEME_STORAGE_KEY, 'classic')

    expect(applyOrangeTheme()).toBe('classic')
    expect(document.documentElement.classList.contains(ORANGE_THEME_ROOT_CLASS)).toBe(false)
  })

  it('setOrangeTheme 会持久化并立即生效', () => {
    setOrangeTheme('classic')
    expect(localStorage.getItem(ORANGE_THEME_STORAGE_KEY)).toBe('classic')
    expect(document.documentElement.classList.contains(ORANGE_THEME_ROOT_CLASS)).toBe(false)

    setOrangeTheme('blueprint')
    expect(localStorage.getItem(ORANGE_THEME_STORAGE_KEY)).toBe('blueprint')
    expect(document.documentElement.classList.contains(ORANGE_THEME_ROOT_CLASS)).toBe(true)
  })

  it('toggleOrangeTheme 在两种外观之间往返', () => {
    expect(toggleOrangeTheme()).toBe('classic')
    expect(document.documentElement.classList.contains(ORANGE_THEME_ROOT_CLASS)).toBe(false)

    expect(toggleOrangeTheme()).toBe('blueprint')
    expect(document.documentElement.classList.contains(ORANGE_THEME_ROOT_CLASS)).toBe(true)
  })

  it('localStorage 不可用时回退默认主题而不抛错', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('storage disabled')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('storage disabled')
    })

    expect(readOrangeTheme()).toBe('blueprint')
    expect(() => setOrangeTheme('classic')).not.toThrow()
    expect(document.documentElement.classList.contains(ORANGE_THEME_ROOT_CLASS)).toBe(false)
  })
})
