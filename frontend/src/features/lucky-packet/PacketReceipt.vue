<template>
  <section
    role="status"
    class="receipt relative isolate overflow-hidden rounded-2xl bg-gradient-to-br from-red-700 to-orange-700 px-5 py-6 text-center text-white shadow-sm"
  >
    <p class="text-sm font-medium text-amber-100">{{ t(successKey(result)) }}</p>
    <p class="my-2 text-4xl font-bold tabular-nums tracking-tight">
      <span class="mr-1 text-2xl text-amber-200">$</span>{{ result.value.toFixed(2) }}
    </p>
    <p class="text-sm">{{ t(result.repeated ? 'orangePacket.previous' : 'orangePacket.credited') }}</p>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { successKey, type PacketResult } from './packet'

defineProps<{ result: PacketResult }>()
const { t } = useI18n()
</script>

<style scoped>
.receipt::before {
  position: absolute;
  z-index: -1;
  inset: -90% -10% 33%;
  content: '';
  border-bottom: 1px solid rgb(255 226 139 / 32%);
  border-radius: 50%;
  background: rgb(255 167 71 / 12%);
}
@media (prefers-reduced-motion: no-preference) {
  .receipt p:nth-child(2) { animation: reveal .32s ease-out; }
  @keyframes reveal {
    from { opacity: 0; transform: translateY(6px) scale(.94); }
  }
}
</style>
