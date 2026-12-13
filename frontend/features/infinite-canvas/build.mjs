// Orange 特有：独立工作台构建。仅在升级画布时运行：node build.mjs <只读 infinite-canvas 仓库>
// 常规构建直接发布已审阅的静态包，不依赖参考目录、GitHub 或第二套运行时。
import { execFileSync } from 'node:child_process'
import {
  copyFileSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  unlinkSync,
  writeFileSync
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

const revision = '63f6c597911a18954ea7ae26aa0b56dea27fbfce'
const target = resolve(import.meta.dirname, '../../public/orange-canvas')
const root = mkdtempSync(join(tmpdir(), 'orange-web-'))
const run = (cmd, args) => execFileSync(cmd, args, { cwd: root, stdio: 'inherit' })
if (!process.argv[2]) throw new Error('请指定 infinite-canvas 本地仓库')
run('git', ['-C', resolve(process.argv[2]), 'archive', revision, '-o', join(root, 'source.tar')])
run('tar', ['-xf', 'source.tar'])
execFileSync(
  'pnpm',
  ['--filter', '@infinite-canvas/web...', 'install', '--frozen-lockfile', '--ignore-scripts'],
  { cwd: root, stdio: 'inherit', shell: process.platform === 'win32' }
)
const app = join(root, 'apps/web')
const src = join(root, 'packages/workbench/src')
// 仅改临时快照，匹配失败则拒绝升级，防止存储命名空间或节点模型回退到上游默认值。
function replace(path, pattern, value) {
  const file = join(src, path)
  const before = readFileSync(file, 'utf8')
  const after = before.replace(pattern, value)
  if (after === before) throw new Error(`核对上游挂载点：${path}`)
  writeFileSync(file, after)
}
for (const path of [
  'utils/indexed-db.ts',
  'stores/use-config-store.ts',
  'stores/use-theme-store.ts',
  'stores/use-prompt-source-store.ts',
  'components/canvas/canvas-image-toolbar-preferences.ts'
]) {
  replace(
    path,
    /"(infinite-canvas-v1[^"\n]*|canvas-image-toolbar-preferences)"/g,
    '($& + ":orange:" + document.documentElement.dataset.canvasOwner)'
  )
}
// 生成结果和内联参考图直接解码，不依赖站点 connect-src 放行 data:。
copyFileSync(join(import.meta.dirname, 'orange_image_blob.ts'), join(src, 'services/orange_image_blob.ts'))
replace(
  'services/image-storage.ts',
  'export async function fetchImageBlob(url: string, options?: ImageReadOptions) {',
  'import { orangeImageBlob } from "./orange_image_blob";\n$&\n    if (url.startsWith("data:")) return orangeImageBlob(url, options?.signal);'
)
// 不启动远程提示词轮询、插件加载或版本检查；保留本地节点和作者链接。
replace(
  'components/layout/app-providers.tsx',
  '<ClientRootInit>{children}</ClientRootInit>',
  '{children}'
)
replace(
  'components/layout/user-status-actions.tsx',
  'actions.map(',
  'actions.filter(({item}) => !["builtin:config", "builtin:version", "builtin:agent"].includes(item.id)).map('
)
replace(
  'lib/canvas/node-creation-menus.tsx',
  'choices.flatMap(',
  'choices.filter(item => item.type !== CanvasNodeType.Video && item.type !== CanvasNodeType.Audio).flatMap('
)
// 顶栏选择同时作用于节点显示和实际提交，不能复用旧画布里保存的另一个密钥。
replace(
  'stores/use-config-store.ts',
  'const defaultModel = capability ===',
  'if (capability === "image") return config.imageModel; const defaultModel = capability ==='
)
// 默认创建位置给输入框和底部工具栏留出空间；不改变已保存的视口与节点坐标。
replace(
  'lib/canvas/node-creation-menus.tsx',
  '{ ...getCanvasCenter() }',
  '{ ...getCanvasCenter(), y: getCanvasCenter().y - (choice.type === CanvasNodeType.Image ? 124 / session.getSnapshot().viewport.k : 0) }'
)
replace(
  'components/canvas/canvas-node-prompt-panel.tsx',
  'thin-scrollbar h-40 w-full',
  'thin-scrollbar h-[clamp(48px,calc(30dvh-150px),160px)] w-full'
)
replace(
  'components/canvas/canvas-node-prompt-panel.tsx',
  /<ModelPicker [^\n]+capability="image"[^\n]+\/>/,
  '<span className="max-w-[150px] truncate text-xs">{config.imageModel.split("::").pop() || "请在顶部选择模型"}</span>'
)
replace(
  'pages/canvas/hooks/use-node-generation.ts',
  'savedImageMetadata.model || effectiveConfig.imageModel',
  'effectiveConfig.imageModel'
)
// Orange 特有：旧节点可能记住 GPT 的多张设置，必须在工作台并发拆单前限制非 GPT 模型。
copyFileSync(join(import.meta.dirname, '../../src/features/infinite-canvas/orange_image_models.ts'), join(src, 'lib/orange_image_models.ts'))
copyFileSync(join(import.meta.dirname, 'orange_settings.tsx'), join(src, 'components/canvas/orange_settings.tsx'))
replace(
  'components/canvas/canvas-node-prompt-panel.tsx',
  'import { CanvasImageSettingsPopover } from "./canvas-image-settings-popover";',
  'import { OrangeImageSettings as CanvasImageSettingsPopover } from "./orange_settings";'
)
replace(
  'pages/canvas/hooks/use-node-generation.ts',
  'const count = getGenerationCount(generationConfig.count);',
  'const count = orangeFamily(effectiveConfig.imageModel.split("::").pop() || "") === "gpt" ? getGenerationCount(generationConfig.count) : 1;'
)
replace('pages/canvas/hooks/use-node-generation.ts', /^/, 'import { canvasFamily as orangeFamily } from "@workbench/lib/orange_image_models";\n')
for (const name of ['orange_entry.ts', 'orange_workbench.tsx', 'orange_build.mjs'])
  copyFileSync(join(import.meta.dirname, name), join(app, name))
mkdirSync(target, { recursive: true })
process.chdir(app)
const { bundle } = await import(pathToFileURL(join(app, 'orange_build.mjs')))
const result = await bundle(join(root, 'release'))
for (const asset of result.output)
  copyFileSync(join(root, 'release', asset.fileName), join(target, asset.fileName))
// 只清理本目录由上一次 Vite 输出的带哈希块，不碰手工文件或参考仓库。
for (const file of readdirSync(target)) {
  if (
    /^[\w.-]+-[a-zA-Z0-9_-]{8}\.js$/.test(file) &&
    !result.output.some((asset) => asset.fileName === file)
  )
    unlinkSync(join(target, file))
}
copyFileSync(join(root, 'LICENSE'), join(target, 'LICENSE.txt'))
copyFileSync(join(src, '../public/logo.svg'), join(target, 'logo.svg'))
