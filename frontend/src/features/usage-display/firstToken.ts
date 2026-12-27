// Orange 特有：个人页面只接收耗时和请求体大小，管理员页面额外读取传输诊断。
export interface FirstTokenTiming {
  first_token_ms: number
  prepare_ms: number | null
  connection_ms: number | null
  write_ms: number | null
  headers_ms: number | null
  output_ms: number | null
  request_bytes: number | null
}

export interface FirstTokenDetail extends FirstTokenTiming {
  sent_bytes: number | null
  request_encoding: string
  response_encoding: string
  protocol: string
  reused: boolean | null
  other_in_flight: number
  switches: number
  attempts: number
  compression_verified?: boolean | null
  compression_reason?: string
  compression_us?: number | null
}

export function firstTokenStages(d: FirstTokenTiming | FirstTokenDetail) {
  const stages = [
    { key: 'attempts' in d && d.attempts > 1 ? 'retry' : 'prepare', ms: d.prepare_ms, color: 'bg-sky-400' },
    { key: 'connection', ms: d.connection_ms, color: 'bg-violet-400' },
    { key: 'write', ms: d.write_ms, color: 'bg-teal-400' },
    { key: 'headers', ms: d.headers_ms, color: 'bg-amber-400' },
    { key: 'output', ms: d.output_ms, color: 'bg-rose-400' }
  ]
  const rest = d.first_token_ms - stages.reduce((sum, stage) => sum + (stage.ms ?? 0), 0)
  if (rest > 0) stages.push({ key: 'unknown', ms: rest, color: 'bg-slate-400' })
  return stages.map(stage => ({
    ...stage,
    percent: d.first_token_ms > 0 && stage.ms != null ? stage.ms * 100 / d.first_token_ms : 0
  }))
}

export function formatSeconds(ms: number | null) {
  if (ms == null) return '—'
  if (ms > 0 && ms < 1) return '<0.001 s'
  return (ms / 1000).toFixed(3) + ' s'
}

export function formatSavingsPercent(saved: number, raw: number) {
  if (!raw) return '—'
  const percent = saved / raw * 100
  return percent > 0 && percent < 0.1 ? '<0.1%' : percent.toFixed(1) + '%'
}

export function formatBodySize(bytes: number | null) {
  if (bytes == null) return '—'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KiB`
  return `${(bytes / 1024 / 1024).toFixed(2)} MiB`
}
