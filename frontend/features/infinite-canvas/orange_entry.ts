// Orange 特有：在加载工作台的模块级 store 之前，先为当前用户初始化存储。
import '@infinite-canvas/workbench/styles/app.css'
import { prepareBrowserStorage } from '@workbench/services/storage/browser-stores'
import { createBrowserStorage } from '@workbench/services/storage/browser'
import { initializeStorage } from '@workbench/services/storage/runtime'
import { initializeNetwork } from '@workbench/services/network/runtime'
import { inferMediaRatio } from '@workbench/lib/media-size'
import { initializeModels } from '@workbench/services/api/models/runtime'
import { initializeChannels } from '@workbench/services/channels/runtime'
import { initializePlugins } from '@workbench/services/plugins/runtime'
import { initializeWorkspaceConfig } from '@workbench/services/workspace-config/runtime'
import { createBrowserWorkspaceConfig } from '@workbench/services/workspace-config/browser'

export async function mount(element, generate) {
  if (!/^\d+$/.test(document.documentElement.dataset.canvasOwner || '')) throw new Error('Missing owner')
  await prepareBrowserStorage()
  initializeStorage(createBrowserStorage())
  initializeWorkspaceConfig(createBrowserWorkspaceConfig())
  initializeNetwork({kind:'browser', url: url => url})
  initializeChannels({load:async()=>[], save:async()=>[], listModels:async()=>[]})
  initializePlugins({list:async()=>[]})
  const { readImageBlob } = await import('@workbench/services/image-storage')
  const unsupported = async () => { throw new Error('本站画布目前仅支持图片生成') }
  initializeModels({
    async generateImages({call, prompt, images, options}, {signal} = {}) {
      const files = await Promise.all(images.map(({storageKey,url}) => {
        if (!storageKey && !/^(data:image\/|blob:)/.test(url || '')) throw new Error('请先将参考图上传至画布')
        return readImageBlob(storageKey, url, {signal})
      }))
      return generate(Number(call.groupId), call.model, prompt, files, { ...options, ratio: options.size ? inferMediaRatio(options.size) : undefined }, signal)
    },
    generateText:unsupported, generateAudio:unsupported, createVideoTask:unsupported,
    queryVideoTask:unsupported, fetchText:unsupported
  })
  const { render } = await import('./orange_workbench')
  return render(element)
}
