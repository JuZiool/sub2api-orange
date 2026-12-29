<template>
  <details v-if="!policy.stale && policy.active_coding && (codec || grants.length)" class="space-y-2 text-xs">
    <summary class="cursor-pointer font-medium">
      {{ t('oc.streamUpload') }}
      <span v-if="codec" class="ml-1 font-normal" :class="enabled ? 'text-emerald-600 dark:text-emerald-400' : 'text-gray-500 dark:text-dark-300'">
        {{ t('oc.' + codec) }} · {{ t(enabled ? 'oc.active' : 'oc.streamOff') }}
      </span>
    </summary>
    <p class="leading-5 text-gray-500 dark:text-dark-300">{{ t('oc.streamHint') }}</p>
    <template v-if="codec && !enabled">
      <p class="leading-5 text-gray-500 dark:text-dark-300">{{ t('oc.streamDirectHint') }}</p>
      <button type="button" class="btn btn-primary btn-sm" :disabled="disabled || busy" @click="emit('enable')">
        {{ t('oc.streamDirect') }}
      </button>
      <details class="space-y-2">
        <summary class="cursor-pointer font-medium">{{ t('oc.streamOptional') }}</summary>
        <label class="flex flex-col gap-1 font-medium">
          {{ t('oc.model') }}
          <input v-model.trim="model" class="input" maxlength="256" :placeholder="t('oc.modelHint')" :disabled="busy" @keydown.enter.prevent />
        </label>
        <p class="leading-5 text-gray-500 dark:text-dark-300">{{ t('oc.streamCost', { codec: t('oc.' + codec) }) }}</p>
        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="disabled || busy || !model" @click="emit('verify')">
            {{ t('oc.streamEnable') }}
          </button>
          <button v-if="testing" type="button" class="btn btn-secondary btn-sm" @click="emit('stop')">{{ t('oc.stop') }}</button>
        </div>
      </details>
    </template>
    <p v-if="attempt" class="flex flex-wrap justify-between gap-1 tabular-nums">
      <span>{{ t('oc.' + attempt.encoding) }} · {{ t('oc.' + attempt.result) }} {{ attempt.status || '' }}</span>
      <span>{{ attempt.raw }} B → {{ attempt.sent ? attempt.sent + ' B' : '—' }}</span>
    </p>
    <div v-if="grants.length" class="flex flex-wrap items-center justify-between gap-2">
      <span>{{ t('oc.streamGrants', { codecs: grants.map(code => t('oc.' + code)).join(' / ') }) }}</span>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="disabled || busy" @click="emit('disable')">
        {{ t('oc.streamDisable') }}
      </button>
    </div>
  </details>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { streamCodec, streamGrants, type CompressionAttempt, type Policy } from './types'

const props = defineProps<{
  policy: Policy
  attempt?: CompressionAttempt
  busy: boolean
  testing: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ enable: []; verify: []; disable: []; stop: [] }>()
const model = defineModel<string>({ required: true })
const { t } = useI18n()
const codec = computed(() => streamCodec(props.policy))
const grants = computed(() => streamGrants(props.policy))
const enabled = computed(() => codec.value && grants.value.includes(codec.value))
</script>
