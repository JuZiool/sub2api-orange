<template>
  <BaseDialog :show="show" :title="t('orangeAdminUserKeys.edit')" width="wide" :z-index="100000021" @close="emit('close')">
    <div v-if="loading" class="py-6 text-center text-sm">{{ t('common.loading') }}</div>
    <div v-else-if="error" role="alert" class="space-y-3 text-sm text-red-600">
      <p>{{ error }}</p>
      <button type="button" class="btn btn-secondary" @click="load">{{ t('orangeAdminUserKeys.retry') }}</button>
    </div>
    <div v-else-if="current" class="space-y-4">
      <p class="text-sm text-gray-500">{{ t('orangeAdminUserKeys.editHint') }}</p>
      <label class="block text-sm">
        <span>{{ t('orangeAdminUserKeys.mode') }}</span>
        <select v-model="mode" class="input mt-1 w-full" :disabled="saving" @change="changeMode">
          <option value="none">{{ t('orangeAdminUserKeys.normal') }}</option>
          <option value="fallback">{{ t('orangeAdminUserKeys.fallback') }}</option>
          <option value="aggregate">{{ t('orangeAdminUserKeys.aggregate') }}</option>
        </select>
      </label>
      <div v-for="(id, index) in ids" :key="index" class="space-y-1 rounded-lg border border-gray-200 p-3 dark:border-dark-600">
        <div class="flex items-center gap-2">
          <span class="w-10 shrink-0 text-xs">{{ index === 0 ? t('orangeAdminUserKeys.primary') : `#${index + 1}` }}</span>
          <select v-model.number="ids[index]" :aria-label="t('orangeAdminUserKeys.member', { priority: index + 1 })" class="input min-w-0 flex-1" :disabled="saving">
            <option :value="0" disabled>{{ t('keys.selectGroup') }}</option>
            <option v-if="id && !choices(index).some((option) => option.group.id === id)" :value="id" disabled>{{ memberName(id) }} — {{ t('orangeAdminUserKeys.unavailable') }}</option>
            <option v-for="option in choices(index)" :key="option.group.id" :value="option.group.id">
              {{ option.group.name }}{{ option.auto_grant ? ` (${t('orangeAdminUserKeys.autoGrant')})` : '' }}
            </option>
          </select>
          <button type="button" class="text-xs text-red-600 disabled:opacity-50" :disabled="saving" @click="remove(index)">{{ t('orangeAdminUserKeys.remove') }}</button>
        </div>
        <p v-if="memberState(id) !== 'available'" class="text-xs text-amber-600">{{ t(`orangeAdminUserKeys.states.${memberState(id)}`) }}</p>
      </div>
      <div class="flex flex-wrap gap-3">
        <button v-if="mode === 'aggregate' && ids.length < current.orange_group_chain.constraints.max_group_count" type="button" class="btn btn-secondary" :disabled="saving" @click="ids.push(0)">{{ t('orangeAdminUserKeys.add') }}</button>
        <button v-if="ids.length === 0" type="button" class="btn btn-secondary" :disabled="saving" @click="ids.push(0)">{{ t('orangeAdminUserKeys.bind') }}</button>
        <button v-if="ids.length" type="button" class="text-sm text-red-600" :disabled="saving" @click="unbind">{{ t('orangeAdminUserKeys.unbind') }}</button>
      </div>
      <p v-if="willRemove.length" class="rounded-lg bg-amber-50 p-3 text-sm text-amber-800 dark:bg-amber-900/20 dark:text-amber-300">
        {{ t('orangeAdminUserKeys.removals', { names: willRemove.map(memberName).join('、') }) }}
      </p>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button type="button" class="btn btn-primary" :disabled="!valid || saving || loading || !!error" @click="submit">{{ t('common.save') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
// Orange 特有：管理员完整链编辑器，每次打开读取权威配置，不触发用户端读时自愈。
import { computed, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { getAdminOrangeKeyChain } from '@/api/orange'
import type { AdminChainMode, AdminChainState, OrangeAdminApiKey } from './types'

const props = defineProps<{ show: boolean; row: OrangeAdminApiKey; saving: boolean }>()
const emit = defineEmits<{
  (event: 'close'): void
  (event: 'save', mode: AdminChainMode, ids: number[], revision: string): void
}>()
const { t } = useI18n()
const current = ref<OrangeAdminApiKey | null>(null)
const mode = ref<AdminChainMode>('none')
const ids = ref<number[]>([])
const loading = ref(false)
const error = ref('')
let epoch = 0
async function load() {
  const version = ++epoch
  current.value = null
  error.value = ''
  loading.value = true
  try {
    const key = await getAdminOrangeKeyChain(props.row.id)
    if (version !== epoch) return
    current.value = key
    mode.value = key.orange_group_chain.mode
    ids.value = key.orange_group_chain.members.map((member) => member.group_id)
  } catch (failure: unknown) {
    if (version === epoch) error.value = (failure as { message?: string })?.message || t('orangeAdminUserKeys.loadFailed')
  } finally {
    if (version === epoch) loading.value = false
  }
}
watch(() => [props.show, props.row.id] as const, ([show]) => { epoch++; if (show) void load() }, { immediate: true })
onUnmounted(() => { epoch++ })
function changeMode() {
  if (mode.value === 'none') ids.value = ids.value.slice(0, 1)
  else if (mode.value === 'fallback') ids.value = [ids.value[0] ?? 0, ids.value[1] ?? 0]
  else if (ids.value.length < 2) ids.value = [ids.value[0] ?? 0, 0]
}
function remove(index: number) {
  ids.value.splice(index, 1)
  if (ids.value.length < 2) mode.value = 'none'
}
function unbind() { ids.value = []; mode.value = 'none' }
function memberName(id: number) {
  return props.row.orange_group_context?.items.find((option) => option.group.id === id)?.group.name
    ?? current.value?.orange_group_chain.members.find((member) => member.group_id === id)?.group?.name ?? `#${id}`
}
function memberState(id: number): AdminChainState {
  return current.value?.orange_group_chain.members.find((member) => member.group_id === id)?.state ?? 'available'
}
function choices(index: number) {
  const primary = props.row.orange_group_context?.items.find((option) => option.group.id === ids.value[0])?.group
  return (props.row.orange_group_context?.items ?? []).filter((option) =>
    (option.can_bind || (index === 0 && option.auto_grant)) &&
    !ids.value.some((id, position) => position !== index && id === option.group.id) &&
    (index === 0 || !primary || (primary.platform === option.group.platform && primary.subscription_type === option.group.subscription_type)))
}
const willRemove = computed(() => (current.value?.orange_group_chain.members ?? []).map((member) => member.group_id).filter((id) => !ids.value.includes(id)))
const valid = computed(() => !!current.value && ids.value.every((id) => id > 0) && new Set(ids.value).size === ids.value.length &&
  (mode.value === 'none' ? ids.value.length <= 1 : mode.value === 'fallback' ? ids.value.length === 2 : ids.value.length >= 2))
function submit() {
  if (valid.value && current.value) emit('save', mode.value, [...ids.value], current.value.orange_group_chain.revision)
}
</script>
