import type { Ref } from 'vue'
import type { OrangeIQTestResult } from '@/api/orange'

export type IQAttemptState = 'queued' | 'running' | 'done' | 'failed' | 'canceled'

export interface IQAttempt {
  key: string
  groupId: number
  groupName: string
  groupPlatform: string
  state: IQAttemptState
  result?: OrangeIQTestResult
  error?: string
}

export function appendIQAttempts(attempts: Ref<IQAttempt[]>, batch: IQAttempt[]): IQAttempt[] {
  const start = attempts.value.length
  attempts.value.push(...batch)
  // Workers must mutate the reactive rows in state, not the raw objects in batch.
  return attempts.value.slice(start)
}
