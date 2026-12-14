import { apiClient } from './client'

export interface OrangeDowngradeQuestion {
  prompt: string
  expected_answer: string
  match_mode: 'integer' | 'text'
}

export interface OrangeDowngradeConfig {
  group_ids: number[]
  model: string
  reasoning_effort: string
  append_answer_only: boolean
  cron_expression: string
  concurrency: number
  questions: OrangeDowngradeQuestion[]
  updated_at?: string
}

export interface OrangeDowngradeResult {
  group_id: number
  group_name: string
  group_platform: string
  model: string
  reasoning_effort: string
  account_id?: number
  account_name?: string
  prompt: string
  answer: string
  expected_answer: string
  verdict: 'correct' | 'incorrect' | 'unknown'
  passed: boolean
  status: string
  error_message?: string
  started_at?: string
  duration_ms?: number
  finished_at: string
}

export interface OrangeDowngradeLatest {
  last_run_at?: string
  results: OrangeDowngradeResult[]
}

export async function getOrangeDowngradeConfig(): Promise<OrangeDowngradeConfig> {
  const { data } = await apiClient.get<OrangeDowngradeConfig>('/admin/orange/downgrade-test/config')
  return data
}

export async function saveOrangeDowngradeConfig(value: OrangeDowngradeConfig): Promise<OrangeDowngradeConfig> {
  const { data } = await apiClient.put<OrangeDowngradeConfig>('/admin/orange/downgrade-test/config', value)
  return data
}

export async function getOrangeDowngradeLatestForAdmin(): Promise<OrangeDowngradeLatest> {
  const { data } = await apiClient.get<OrangeDowngradeLatest>('/admin/orange/downgrade-test/latest')
  return data
}

export async function runOrangeDowngradeNow(): Promise<void> {
  await apiClient.post('/admin/orange/downgrade-test/run')
}

export async function getOrangeDowngradeLatest(): Promise<OrangeDowngradeLatest> {
  const { data } = await apiClient.get<OrangeDowngradeLatest>('/orange/downgrade-test/latest')
  return data
}
