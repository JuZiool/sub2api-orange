<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import { useAuthStore } from '@/stores/auth'
import { getOrangeCanvasKeys, type OrangeCanvasKey } from '@/api/orange'
import { canvasFamily, usesChat } from './orange_image_models'
import { canvasModels, generateImages } from './orange_gateway'
import { mountWorkbench, type CanvasHandle } from './orange_host'

const { t } = useI18n()
const auth = useAuthStore()
const owner = auth.user!.id
const preference = `orange:canvas:${owner}`
const frame = ref<HTMLIFrameElement>()
const keys = ref<OrangeCanvasKey[]>([])
const keyId = ref(0)
const models = ref<string[]>([])
const model = ref('')
const busy = ref(true)
const failed = ref(false)
const error = ref(false)
const lifetime = new AbortController()
let catalog: AbortController | undefined
let canvas: CanvasHandle | undefined
const status = computed(() => {
  if (failed.value) return 'failed'
  if (busy.value) return 'loading'
  if (error.value) return 'loadError'
  if (!keyId.value) return 'noKeys'
  return model.value ? '' : 'noModels'
})

function selectModel() {
  canvas?.select(keyId.value, model.value)
  if (!model.value) return
  localStorage.setItem(preference, String(keyId.value))
  localStorage.setItem(`${preference}:${keyId.value}`, model.value)
}

async function refresh(reloadKeys = true) {
  catalog?.abort()
  catalog = new AbortController()
  const { signal } = catalog
  busy.value = true
  error.value = false
  models.value = []
  model.value = ''
  canvas?.select(0, '')
  try {
    if (reloadKeys) {
      keys.value = []
      const result = await getOrangeCanvasKeys(signal)
      signal.throwIfAborted()
      keys.value = result
      const saved = keyId.value || Number(localStorage.getItem(preference))
      const eligible = result.filter((key) => !key.issue)
      keyId.value = eligible.find((key) => key.id === saved)?.id || eligible[0]?.id || 0
    }
    if (!keyId.value) return
    const names = await canvasModels(owner, keyId.value, signal)
    signal.throwIfAborted()
    models.value = names
    const saved = localStorage.getItem(`${preference}:${keyId.value}`)
    model.value = names.find((name) => name === saved) || names[0] || ''
    selectModel()
  } catch {
    if (!signal.aborted) error.value = true
  } finally {
    if (!signal.aborted) busy.value = false
  }
}

function checkOwner() {
  let stored
  try {
    stored = JSON.parse(localStorage.getItem('auth_user') || 'null')
  } catch {
    /* 会话已失效 */
  }
  if (stored?.id !== owner || auth.user?.id !== owner) {
    lifetime.abort()
    window.location.reload()
  }
}
function onStorage(event: StorageEvent) {
  if (event.key === 'auth_user' || !event.key) checkOwner()
}
watch(() => auth.user?.id, checkOwner)
onMounted(async () => {
  window.addEventListener('storage', onStorage)
  window.addEventListener('pageshow', checkOwner)
  try {
    canvas = await mountWorkbench(
      frame.value!,
      owner,
      lifetime.signal,
      (id, name, prompt, files, options, signal) => {
        checkOwner()
        if (!id || id !== keyId.value || !name || name !== model.value)
          throw new Error('请确认当前密钥和生图模型')
        const signals = [lifetime.signal, AbortSignal.timeout(600000)]
        if (signal) signals.push(signal)
        return generateImages(owner, id, name, prompt, files, options, AbortSignal.any(signals))
      }
    )
    if (lifetime.signal.aborted) {
      canvas.destroy()
      return
    }
    await refresh()
  } catch {
    failed.value = true
  }
})
onBeforeUnmount(() => {
  window.removeEventListener('storage', onStorage)
  window.removeEventListener('pageshow', checkOwner)
  catalog?.abort()
  lifetime.abort()
  canvas?.destroy()
})
</script>

<template>
  <AppLayout class="oc-layout">
    <div class="orange-canvas bg-white text-gray-800 dark:bg-dark-900 dark:text-dark-100">
      <div class="oc-bar">
        <button
          type="button"
          class="oc-brand"
          :title="t('orangeCanvas.library')"
          @click="canvas?.library()"
        >
          <span class="oc-logo" aria-hidden="true" />{{ t('orangeCanvas.library') }}
        </button>
        <span class="oc-local" :title="t('orangeCanvas.local')">{{ t('orangeCanvas.ready') }}</span>
        <div class="oc-fields">
          <label>
            <span>{{ t('orangeCanvas.key') }}</span>
            <select v-model="keyId" :disabled="!keys.length" @change="refresh(false)">
              <option v-if="!keyId" :value="0" disabled>—</option>
              <option v-for="key in keys" :key="key.id" :value="key.id" :disabled="!!key.issue">
                {{ key.name }} · {{ key.mask
                }}{{ key.issue ? ` (${t(`orangeCanvas.issue.${key.issue}`)})` : '' }}
              </option>
            </select>
          </label>
          <label>
            <span>{{ t('orangeCanvas.model') }}</span>
            <select v-model="model" :disabled="!models.length" @change="selectModel">
              <option v-if="!model" value="" disabled>—</option>
              <option v-for="name in models" :key="name" :value="name">{{ name }}</option>
            </select>
          </label>
          <button
            type="button"
            class="oc-refresh"
            :title="t('orangeCanvas.refresh')"
            :aria-label="t('orangeCanvas.refresh')"
            :disabled="busy"
            @click="refresh()"
          >
            ↻
          </button>
        </div>
        <RouterLink class="oc-keys" to="/keys">{{ t('orangeCanvas.keys') }} →</RouterLink>
      </div>
      <div v-if="status" role="status" class="oc-status">{{ t(`orangeCanvas.${status}`) }}</div>
      <div v-else-if="usesChat(canvasFamily(model))" role="status" class="oc-status">
        {{ t('orangeCanvas.chatNotice') }}
      </div>
      <iframe ref="frame" class="oc-root" :title="t('orangeCanvas.title')" />
    </div>
  </AppLayout>
</template>

<style scoped>
/* 只调整画布页的内容插槽；侧栏宽度和顶部栏高度仍由 AppLayout 决定。 */
.oc-layout :deep(.orange-layout-main) {
  display: flex;
  flex-direction: column;
  min-height: 0;
  height: 100dvh;
}
.oc-layout :deep(.orange-layout-main > main) {
  flex: 1;
  min-height: 0;
  padding: 0;
}
.orange-canvas {
  container-type: inline-size;
  height: 100%;
  display: flex;
  flex-direction: column;
}
.oc-root {
  min-height: 0;
  flex: 1;
  width: 100%;
  border: 0;
}
.oc-bar,
.oc-fields,
.oc-bar label,
.oc-brand {
  display: flex;
  align-items: center;
  gap: 10px;
}
.oc-bar {
  padding: 10px 18px;
  border-bottom: 1px solid #8883;
  flex-wrap: wrap;
  gap: 16px;
}
.oc-bar a,
.oc-bar button {
  color: inherit;
  cursor: pointer;
  white-space: nowrap;
  text-decoration: none;
  background: none;
  border: 0;
  padding: 0;
}
.oc-bar .oc-brand {
  font-weight: 650;
  font-size: 16px;
  gap: 7px;
}
.oc-bar .oc-logo {
  width: 21px;
  height: 21px;
  background: currentColor;
  mask: url('/orange-canvas/logo.svg') center/contain no-repeat;
}
.oc-bar .oc-refresh {
  font-size: 21px;
  line-height: 1.5;
  min-width: 26px;
  text-align: center;
}
.oc-bar .oc-local,
.oc-bar label {
  font-size: 12px;
  @apply text-gray-500 dark:text-dark-300;
  white-space: nowrap;
}
.oc-fields {
  margin-left: auto;
  gap: 18px;
}
.oc-bar select {
  border-radius: 8px;
  padding: 7px 10px;
  border: 1px solid #8885;
  @apply bg-white text-gray-800 dark:bg-dark-800 dark:text-dark-100;
  font-size: 13px;
  max-width: 240px;
  min-width: 128px;
  cursor: pointer;
}
.oc-bar .oc-keys {
  font-size: 13px;
}
.oc-bar a:hover,
.oc-bar button:hover {
  color: #ef8239;
}
.oc-status {
  padding: 7px 12px;
  text-align: center;
  background: #f6901f16;
  color: inherit;
  font-size: 13px;
}
@container (max-width: 970px) {
  .oc-bar {
    gap: 8px;
    padding: 8px 12px;
  }
  .oc-fields {
    order: 5;
    width: 100%;
    gap: 8px;
  }
  .oc-fields label {
    flex: 1;
    min-width: 0;
    gap: 5px;
  }
  .oc-bar select {
    min-width: 0;
    flex: 1;
    width: 0;
  }
  .oc-keys {
    margin-left: auto;
  }
  .oc-local {
    display: none;
  }
}
@container (max-width: 480px) {
  .oc-fields label > span {
    @apply sr-only;
  }
  .oc-bar select {
    padding-inline: 5px;
  }
}
</style>
