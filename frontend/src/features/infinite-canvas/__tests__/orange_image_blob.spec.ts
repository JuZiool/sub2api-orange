// @vitest-environment node
import { describe, expect, it } from 'vitest'
import { orangeImageBlob } from '../../../../features/infinite-canvas/orange_image_blob'

describe('Orange canvas image data under the site CSP', () => {
  it('decodes local binary data without a fetch', async () => {
    const blob = orangeImageBlob('data:image/png;base64,iVBORw0KGgo=')
    expect(blob.type).toBe('image/png')
    expect(Array.from(new Uint8Array(await blob.arrayBuffer()))).toEqual([137,80,78,71,13,10,26,10])
  })
  it('rejects non-raster content, invalid base64 and cancelled reads', () => {
    expect(() => orangeImageBlob('data:image/svg+xml;base64,PHN2Zy8+')).toThrow()
    expect(() => orangeImageBlob('data:image/png;base64,@@')).toThrow()
    expect(() => orangeImageBlob('data:image/png;base64,iVBORw0KGgo=', AbortSignal.abort())).toThrow()
  })
})
