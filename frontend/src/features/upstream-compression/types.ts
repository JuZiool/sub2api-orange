import { formatSavingsPercent } from '@/features/usage-display/firstToken'

export type Endpoint = 'responses' | 'chat' | 'messages'
export type Codec = 'zstd' | 'gzip'
export type Mode = 'inherit' | 'off' | 'auto' | Codec
export interface CodecState {
  enabled: boolean
  stream?: boolean
  result?: 'passed' | 'unknown' | 'rejected'
  tested_at?: number
  rejected?: boolean
  paused_until?: number
}
export interface Policy {
  endpoint: Endpoint
  mode: Mode
  active_coding?: Codec | 'identity'
  version: number
  stale?: boolean
  results: Record<Codec, CodecState>
}
export interface CompressionAttempt {
  encoding: Codec | 'identity'
  raw: number
  sent: number
  status?: number
  result: string
  stream?: boolean
}
export interface Report {
  policy: Policy
  attempts?: CompressionAttempt[]
}

// 流式验证只针对后端选定的实际算法，不能用下拉框或旧版普通测试结果推断。
export function streamCodec(policy?: Policy): Codec | undefined {
  const code = policy?.active_coding
  if (!policy || policy.stale || policy.mode === 'inherit' || policy.mode === 'off') return
  if ((code === 'zstd' || code === 'gzip') && policy.results[code].enabled && !policy.results[code].rejected) return code
}

export function streamGrants(policy: Policy): Codec[] {
  return (['zstd', 'gzip'] as const).filter(code => policy.results[code].stream)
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
