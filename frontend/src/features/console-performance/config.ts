// Orange 特有：发布构建显式选择优化项。构建时可单独指定列表，空值恢复原行为。
const production = 'sidebar,usage,trend'
const enabled = new Set((import.meta.env.VITE_ORANGE_CONSOLE_PERF ?? production).split(','))

export const consolePerformance = {
  sidebar: enabled.has('sidebar'),
  usage: enabled.has('usage'),
  trend: enabled.has('trend')
}
