// Orange 特有：个人页面只接收耗时和请求体大小，管理员页面额外读取传输诊断。
import { firstTokenBreakdown } from './firstTokenBreakdown'

interface FirstTokenBase {
  first_token_ms: number
  pre_forward_ms?: number | null
  inbound_read_ms?: number | null
  prepare_ms: number | null
  connection_ms: number | null
  write_ms: number | null
  headers_ms: number | null
  output_ms: number | null
  request_bytes: number | null
}

export interface FirstTokenTiming extends FirstTokenBase {
  includes_wait?: boolean | null
}

export interface FirstTokenDetail extends FirstTokenBase {
  includes_retry?: boolean | null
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
  return firstTokenBreakdown(d).stages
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
