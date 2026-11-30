import { computed, nextTick, ref } from 'vue'
import { describe, expect, it } from 'vitest'
import type { OrangeIQTestResult } from '@/api/orange'
import { appendIQAttempts, type IQAttempt } from '../attempts'

describe('appendIQAttempts', () => {
  it('keeps worker updates reactive for completion and verdict summaries', async () => {
    const attempts = ref<IQAttempt[]>([])
    const batch = appendIQAttempts(attempts, [{
      key: 'group-1',
      groupId: 1,
      groupName: 'Group 1',
      groupPlatform: 'openai',
      state: 'queued'
    }])
    const finishedCount = computed(() => attempts.value.filter((row) => ['done', 'failed', 'canceled'].includes(row.state)).length)
    const correctCount = computed(() => attempts.value.filter((row) => row.result?.verdict === 'correct').length)

    expect(finishedCount.value).toBe(0)
    expect(correctCount.value).toBe(0)

    batch[0].result = { verdict: 'correct' } as unknown as OrangeIQTestResult
    batch[0].state = 'done'
    await nextTick()

    expect(finishedCount.value).toBe(1)
    expect(correctCount.value).toBe(1)
  })
})
