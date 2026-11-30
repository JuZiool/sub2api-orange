import { apiClient } from './client'

export interface OrangeDowngradeQuestion {
  prompt: string
  expected_answer: string
  match_mode: 'integer' | 'text'
}

export interface OrangeDowngradeConfig {
  account_id: number
  model: string
  reasoning_effort: string
  cron_expression: string
  questions: OrangeDowngradeQuestion[]
  updated_at?: string
}

export interface OrangeDowngradeModel {
  id: string
  display_name: string
  reasoning_efforts: string[]
}

export interface OrangeDowngradeAccountCapabilities {
  account_id: number
  account_name: string
  platform: string
  supported: boolean
  reason?: string
  models: OrangeDowngradeModel[]
}

export interface OrangeDowngradeResult {
  group_name: string
  prompt: string
  answer: string
  expected_answer: string
  verdict: 'correct' | 'incorrect' | 'unknown'
  passed: boolean
  status: string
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

export async function getOrangeDowngradeCapabilities(accountId: number): Promise<OrangeDowngradeAccountCapabilities> {
  const { data } = await apiClient.get<OrangeDowngradeAccountCapabilities>(`/admin/orange/downgrade-test/accounts/${accountId}/capabilities`)
  return data
}

export async function getOrangeDowngradeLatest(): Promise<OrangeDowngradeLatest> {
  const { data } = await apiClient.get<OrangeDowngradeLatest>('/orange/downgrade-test/latest')
  return data
}
