/**
 * Orange 特有：图纸风（Blueprint）主题开关。
 *
 * 外观实现全部在 `theme.css`（覆盖层，作用域 `html.theme-blueprint`），本文件只负责：
 * - 在应用挂载前把根 class 挂到 `<html>`（见 `main.ts` 的唯一挂载点）；
 * - 提供读写开关，默认启用主题；`localStorage['orange.theme'] === 'classic'` 时回到上游外观。
 *
 * 回退方式：
 * - 运行时：控制台执行 `localStorage.setItem('orange.theme','classic')` 后刷新；
 * - 代码级：删除 `main.ts` 的两行挂载（import + 调用）即可，上游文件零残留改动。
 */
import './theme.css'

/** localStorage 键：取值 `blueprint`（默认）或 `classic` */
export const ORANGE_THEME_STORAGE_KEY = 'orange.theme'

/** 挂在 `<html>` 上的主题根 class，对应 theme.css 里的作用域 */
export const ORANGE_THEME_ROOT_CLASS = 'theme-blueprint'

export type OrangeThemeName = 'blueprint' | 'classic'

/** 读取当前主题；无值或读取失败（如隐私模式）时按默认主题处理 */
export function readOrangeTheme(): OrangeThemeName {
  try {
    return localStorage.getItem(ORANGE_THEME_STORAGE_KEY) === 'classic' ? 'classic' : 'blueprint'
  } catch {
    return 'blueprint'
  }
}

/** 按主题名切换 `<html>` 上的根 class，返回生效的主题名 */
export function applyOrangeTheme(theme: OrangeThemeName = readOrangeTheme()): OrangeThemeName {
  if (typeof document !== 'undefined') {
    document.documentElement.classList.toggle(ORANGE_THEME_ROOT_CLASS, theme === 'blueprint')
  }
  return theme
}

/** 保存并立即应用主题 */
export function setOrangeTheme(theme: OrangeThemeName): OrangeThemeName {
  try {
    localStorage.setItem(ORANGE_THEME_STORAGE_KEY, theme)
  } catch {
    // localStorage 不可用时只影响记忆，不影响本次渲染
  }
  return applyOrangeTheme(theme)
}

/** 在「图纸风」与上游外观之间来回切换，返回切换后的主题名 */
export function toggleOrangeTheme(): OrangeThemeName {
  return setOrangeTheme(readOrangeTheme() === 'blueprint' ? 'classic' : 'blueprint')
}
