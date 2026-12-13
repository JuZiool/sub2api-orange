// Orange 特有：工作台仅展示当前协议可用的控件，保留 GPT 原版面板。
import type { ComponentProps } from 'react'
import { CanvasImageSettingsPopover } from './canvas-image-settings-popover'
import { canvasFamily } from '@workbench/lib/orange_image_models'
import { modelOptionName } from '@workbench/stores/use-config-store'
import {
  computeMediaSize,
  inferMediaRatio,
  inferMediaScale,
  mediaRatioOptions
} from '@workbench/lib/media-size'

export function OrangeImageSettings(props: ComponentProps<typeof CanvasImageSettingsPopover>) {
  const { config, fixedRatio, onConfigChange } = props
  const family = canvasFamily(modelOptionName(config.imageModel))
  if (!family || family === 'gpt') return <CanvasImageSettingsPopover {...props} />
  if (family === 'nai')
    return <span className="whitespace-nowrap text-xs">Chat 试用 · 1 张 · 默认尺寸</span>
  const ratio = fixedRatio || inferMediaRatio(config.size)
  const scale = inferMediaScale(config.size)
  const displayScale = scale === 'auto' && ratio !== 'auto' ? '1k' : scale
  const change = (s: string, r: string) => onConfigChange('size', computeMediaSize(s, r))
  return (
    <div className="flex items-center gap-1 text-xs">
      <select
        aria-label="分辨率"
        className="h-8 rounded-lg bg-transparent"
        value={displayScale}
        onChange={(e) =>
          change(
            e.target.value,
            e.target.value === 'auto' ? 'auto' : ratio === 'auto' ? '1:1' : ratio
          )
        }
      >
        <option value="auto">自动</option>
        {['1k', '2k', '4k'].map((s) => (
          <option key={s} value={s}>
            {s.toUpperCase()}
          </option>
        ))}
      </select>
      {!fixedRatio && (
        <select
          aria-label="宽高比"
          className="h-8 rounded-lg bg-transparent"
          value={ratio}
          onChange={(e) => change(scale === 'auto' ? '1k' : scale, e.target.value)}
        >
          {mediaRatioOptions.map(({ value }) => (
            <option key={value} value={value}>
              {value === 'auto' ? '自动' : value}
            </option>
          ))}
        </select>
      )}
      <span className="whitespace-nowrap">{family === 'banana' ? 'Chat 试用 · ' : ''}1 张</span>
    </div>
  )
}
