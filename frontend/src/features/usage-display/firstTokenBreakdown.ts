// Orange 特有：两端使用同一份首字明细。旧快照缺少转发前时钟，仍按转发首字计算。
import type { FirstTokenDetail, FirstTokenTiming } from './firstToken'

type Stage = {
  key: 'inbound' | 'prepare' | 'retry' | 'wait' | 'connection' | 'write' | 'headers' | 'output' | 'unknown'
  ms: number | null
  color: string
}

export interface FirstTokenBreakdown {
  totalMs: number | null
  preForwardMs: number | null
  stages: (Stage & { percent: number })[]
  longest?: Stage['key']
  incomplete: boolean
  mixed: boolean
}

function validMs(ms: number | null | undefined): ms is number {
  return ms != null && Number.isSafeInteger(ms) && ms >= 0
}

export function firstTokenBreakdown(
  d: FirstTokenTiming | FirstTokenDetail,
  admin = 'attempts' in d || 'includes_retry' in d
): FirstTokenBreakdown {
  const forward = d.first_token_ms
  if (!validMs(forward)) {
    return { totalMs: null, preForwardMs: null, stages: [], incomplete: true, mixed: false }
  }
  const pre = validMs(d.pre_forward_ms) && Number.isSafeInteger(d.pre_forward_ms + forward)
    ? d.pre_forward_ms : null
  const totalMs = forward + (pre ?? 0)
  const mixed = admin
    ? ('includes_retry' in d && d.includes_retry === true) || ('attempts' in d && (d.attempts > 1 || d.switches > 0))
    : 'includes_wait' in d && d.includes_wait === true

  // 先用原转发首字校验五段，避免新增的转发前时间掩盖出站阶段重叠。
  const timings = [d.prepare_ms, d.connection_ms, d.write_ms, d.headers_ms, d.output_ms]
    .map(ms => validMs(ms) && ms <= forward ? ms : null)
  if (timings.reduce<number>((sum, ms) => sum + (ms ?? 0), 0) > forward) timings.fill(null)
  const [prepare, connection, write, headers, output] = timings
  const stages: Stage[] = []
  let gateway = prepare
  if (pre != null) {
    // 读体已在转发前时间内。任一部分未知时，不把差额算成网关处理。
    const inbound = validMs(d.inbound_read_ms) && d.inbound_read_ms <= pre ? d.inbound_read_ms : null
    stages.push({ key: 'inbound', ms: inbound, color: 'bg-lime-400' })
    gateway = inbound != null && prepare != null ? pre - inbound + prepare : null
  }
  stages.push(
    { key: mixed ? (admin ? 'retry' : 'wait') : 'prepare', ms: gateway, color: 'bg-sky-400' },
    { key: 'connection', ms: connection, color: 'bg-violet-400' },
    { key: 'write', ms: write, color: 'bg-teal-400' },
    { key: 'headers', ms: headers, color: 'bg-amber-400' },
    { key: 'output', ms: output, color: 'bg-rose-400' }
  )
  const rest = totalMs - stages.reduce((sum, stage) => sum + (stage.ms ?? 0), 0)
  if (rest > 0) stages.push({ key: 'unknown', ms: rest, color: 'bg-slate-400' })
  const incomplete = (d.pre_forward_ms != null && pre == null) || rest > 0 || stages.some(s => s.ms == null)
  let longest: Stage['key'] | undefined
  if (pre != null && !mixed && !incomplete && totalMs > 0) {
    const max = Math.max(...stages.map(s => s.ms ?? 0))
    const matches = stages.filter(s => s.ms === max)
    if (matches.length === 1) longest = matches[0].key
  }
  return {
    totalMs, preForwardMs: pre, mixed, incomplete, longest,
    stages: stages.map(s => ({ ...s, percent: totalMs && s.ms != null ? s.ms * 100 / totalMs : 0 }))
  }
}
