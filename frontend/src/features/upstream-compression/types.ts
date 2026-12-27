import { formatSavingsPercent } from '@/features/usage-display/firstToken'

export type Endpoint = 'responses' | 'chat' | 'messages'
export type Codec = 'zstd' | 'gzip'
export type Mode = 'inherit' | 'off' | 'auto' | Codec
export interface CodecState {
  enabled: boolean
  result?: 'passed' | 'unknown' | 'rejected'
  tested_at?: number
  rejected?: boolean
  paused_until?: number
}
export interface Policy {
  endpoint: Endpoint
  mode: Mode
  version: number
  stale?: boolean
  results: Record<Codec, CodecState>
}
export interface Report {
  policy: Policy
  attempts?: Array<{ encoding: Codec | 'identity'; raw: number; sent: number; status?: number; result: string }>
}
export interface StatsRow {
  encoding: Codec | 'identity' | 'excluded'
  raw: number
  sent: number
  count: number
}
export function summarize(rows: StatsRow[]) {
  const total = { raw: 0, sent: 0, compressed: 0, valid: 0, excluded: 0, saved: 0, percent: '—' }
  for (const row of rows) {
    if (row.encoding === 'excluded') {
      total.excluded += row.count
      continue
    }
    total.valid += row.count
    total.raw += row.raw
    total.sent += row.sent
    if (row.encoding !== 'identity') total.compressed += row.count
  }
  total.saved = total.raw - total.sent
  total.percent = formatSavingsPercent(total.saved, total.raw)
  return total
}
