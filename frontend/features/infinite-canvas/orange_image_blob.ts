// Orange 特有：工作台将网关响应转成 data URL 后再次读取。站点 CSP 不允许 fetch(data:)，
// 在本地直接解码位图，不向任何网络地址发起请求，也不修改全局 fetch 或放宽 connect-src。
export function orangeImageBlob(url: string, signal?: AbortSignal): Blob {
  signal?.throwIfAborted()
  const header = /^data:(image\/(?:png|jpe?g|webp|gif|avif));base64,/i.exec(url)
  if (!header) throw new Error('不支持的图片格式')
  const bytes = atob(url.slice(header[0].length))
  const buffer = new Uint8Array(bytes.length)
  for (let i = 0; i < bytes.length; i++) buffer[i] = bytes.charCodeAt(i)
  return new Blob([buffer], { type: header[1] })
}
