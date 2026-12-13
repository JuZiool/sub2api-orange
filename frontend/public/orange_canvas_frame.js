// Orange 特有：模块必须在工作台自己的文档中执行，避免污染控制台的样式、主题和快捷键。
import { mount } from '/orange-canvas/workbench.js'

const style = document.createElement('style')
style.textContent = `
  html, body, #root { height: 100%; margin: 0; overflow: hidden; }
  @media (max-width: 650px) {
    [data-canvas-bottom-toolbar] { left: 10px !important; right: 10px !important; bottom: 8px; }
    [data-region="status"] { display: none; }
  }
`
document.head.append(style)
const root = document.createElement('div')
root.id = 'root'
document.body.append(root)
window.orangeMount = (generate) => mount(root, generate)
