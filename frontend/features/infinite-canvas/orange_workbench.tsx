import { createRoot } from 'react-dom/client'
import { createMemoryRouter, RouterProvider, Navigate } from 'react-router-dom'
import { AppProviders } from '@workbench/components/layout/app-providers'
import CanvasLibrary from '@workbench/pages/canvas'
import CanvasProject from '@workbench/pages/canvas/project'
import { useConfigStore, encodeGroupModel } from '@workbench/stores/use-config-store'
import { canvasFamily, usesChat } from '@workbench/lib/orange_image_models'
import { toast } from 'sonner'

export function render(element: HTMLElement) {
  const router = createMemoryRouter([
    { path:'/canvas', element:<CanvasLibrary/> },
    { path:'/canvas/:id', element:<CanvasProject/> },
    { path:'*', element:<Navigate to="/canvas" replace/> }
  ], {initialEntries:['/canvas']})
  const root = createRoot(element)
  useConfigStore.setState({openConfigDialog: () => toast.info('请在顶部选择密钥与生图模型，本站画布仅支持图片生成。')})
  root.render(<AppProviders><RouterProvider router={router}/></AppProviders>)
  return {
    select(keyId: number, name: string) {
      const id = String(keyId)
      const model = name ? encodeGroupModel(id, name) : ''
      useConfigStore.setState(({config}) => ({config: {
        ...config, model, imageModel:model, canvasImageCount:'1', models:model ? [model] : [],
        channels: model ? [{ id:'orange', name:'Orange', baseUrl:location.origin, groups:[{
          id, name:'本站密钥', hasApiKey:true, apiKey:'', models:[{name,capability:'image',scriptId:usesChat(canvasFamily(name)) ? 'openai-chat-image' : 'openai-image'}]
        }]}] : []
      }}))
    },
    library: () => router.navigate('/canvas'),
    destroy: () => { root.unmount(); router.dispose() }
  }
}
