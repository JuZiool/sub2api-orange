<template>
  <p v-if="auth.isSimpleMode" class="card mx-auto max-w-4xl p-6 text-gray-700 dark:text-gray-200">
    {{ t('orangePurchaseGuide.simpleMode') }}
  </p>
  <div v-else class="mx-auto max-w-4xl space-y-4 text-gray-900 dark:text-white">
    <section class="card p-5 sm:p-8">
      <div class="flex items-center gap-2 text-sm font-medium">
        <Icon name="creditCard" class="shrink-0 text-primary-600 dark:text-primary-400" />
        <span class="break-words">{{ label }}</span>
      </div>
      <dl class="mt-4 w-fit min-w-44 max-w-full rounded-xl bg-gray-100 px-5 py-3 dark:bg-dark-700">
        <dt class="text-sm text-gray-600 dark:text-gray-300">{{ t('orangePurchaseGuide.balance') }}</dt>
        <dd class="mt-1 break-all text-3xl font-semibold tabular-nums">{{ balance }}</dd>
      </dl>
      <h2 class="mt-5 text-xl font-semibold">{{ t('orangePurchaseGuide.title') }}</h2>
      <p class="mt-2 text-sm leading-6 text-gray-600 dark:text-gray-300">
        {{ t('orangePurchaseGuide.description') }}
      </p>
      <div class="mt-5 flex flex-col gap-3 sm:flex-row sm:items-center">
        <a v-if="storeUrl" :href="storeUrl" target="_blank" rel="noopener noreferrer" class="btn btn-primary">
          {{ t('orangePurchaseGuide.buy') }}
          <Icon name="externalLink" size="sm" />
        </a>
        <p v-else class="text-sm text-amber-700 dark:text-amber-300">{{ t('orangePurchaseGuide.unavailable') }}</p>
        <RouterLink to="/redeem" class="btn btn-secondary">
          {{ t('orangePurchaseGuide.redeem') }}
          <Icon name="arrowRight" size="sm" />
        </RouterLink>
      </div>
    </section>

    <section class="card p-5 sm:p-8">
      <h2 class="font-semibold">{{ t('orangePurchaseGuide.steps') }}</h2>
      <ol class="mt-5 grid gap-5 sm:grid-cols-3 sm:gap-3">
        <li v-for="(step, index) in steps" :key="step" class="flex gap-3 sm:block">
          <div class="flex items-center gap-3 sm:mb-3">
            <span class="grid h-6 w-6 place-items-center rounded-full border border-gray-300 text-xs font-medium dark:border-dark-500">
              {{ index + 1 }}
            </span>
            <span v-if="index < steps.length - 1" class="hidden h-px flex-1 bg-gray-200 dark:bg-dark-600 sm:block" />
          </div>
          <div class="text-sm leading-6">
            <h3 class="font-medium">{{ t(`orangePurchaseGuide.${step}`) }}</h3>
            <p class="mt-1 text-gray-600 dark:text-gray-300">{{ t(`orangePurchaseGuide.${step}Hint`) }}</p>
          </div>
        </li>
      </ol>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAuthStore } from '@/stores/auth'

const props = defineProps<{ label: string; url: string }>()
const { t } = useI18n()
const auth = useAuthStore()
const steps = ['choose', 'copy', 'apply'] as const
const balance = computed(() => {
  const value = Number(auth.user?.balance ?? 0)
  return Number.isFinite(value) ? `$${value.toFixed(2)}` : '—'
})

// Only open the configured link on click. Never append embedded-page credentials.
const storeUrl = computed(() => {
  try {
    const url = new URL(props.url)
    if (url.protocol === 'https:' || url.protocol === 'http:') return props.url.trim()
  } catch {
    // Keep redemption available even if the configured store URL is malformed.
  }
  return ''
})
</script>
