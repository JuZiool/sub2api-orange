<template>
  <div class="astra dark" :class="{ 'with-form': auth }">
    <BlackHole />
    <header>
      <router-link to="/home" class="brand" :aria-label="`${siteName} · ${t('orangeAstra.home')}`">
        <img v-if="siteLogo" :src="siteLogo" alt="" />
        <svg v-else viewBox="0 0 48 48" fill="currentColor" aria-hidden="true">
          <path d="M23.5 3C25.7 18.8 27 21 41 23.4 27.4 25 25.2 28 23.5 44 21.6 28.4 20 25.6 6.2 23.4 20.2 21 21.4 18.7 23.5 3Z" />
          <path d="M15.8 22.1C8.5 26.9 2.5 32.9 3.7 35c1.6 2.9 13.4-.7 24-6.9C38.1 22 46 14.6 44.4 12c-1-1.7-5.6-1.5-11.9.9" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" />
          <path d="M35 3.2c.45 4.1 1.2 5 5.1 5.7-3.9.6-4.65 1.6-5.1 5.7-.6-4.1-1.4-5.1-5.3-5.7 3.9-.7 4.7-1.6 5.3-5.7Z" />
        </svg>
        <span>{{ siteName }}</span>
      </router-link>
    </header>
    <main><slot /></main>
    <footer>
      <div class="links">
        <button type="button" :lang="nextLanguage" @click="setLocale(nextLanguage)">
          <Icon name="globe" size="sm" />{{ nextLanguage === 'zh' ? '中文' : 'English' }}
        </button>
        <slot name="links" />
      </div>
      <span class="caption" aria-hidden="true">SAGITTARIUS A*</span>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { setLocale } from '@/i18n'
import Icon from '@/components/icons/Icon.vue'
import BlackHole from './BlackHole.vue'

defineProps<{ siteName: string; siteLogo: string; auth?: boolean }>()
const { t, locale } = useI18n()
const nextLanguage = computed(() => locale.value === 'zh' ? 'en' : 'zh')
</script>

<style scoped>
.astra {
  --serif: 'Noto Serif SC', 'Songti SC', 'Source Han Serif SC', STSong, SimSun, Georgia, serif;
  --edge: 6.1vw;
  --pad: clamp(24px, 5vh, 68px);
  position: relative;
  isolation: isolate;
  display: flex;
  flex-direction: column;
  min-height: 100vh;
  min-height: 100svh;
  padding: var(--pad) var(--edge);
  background: #060914;
  color: #f6f9ff;
  font-family: -apple-system, BlinkMacSystemFont, 'PingFang SC', 'Microsoft YaHei', 'Segoe UI', sans-serif;
}
.with-form {
  --hole-x: 74%;
  --hole-y: 48%;
  --diameter: min(23vw, 42vh);
}
.with-form::before {
  content: '';
  position: fixed;
  inset: 0;
  z-index: -1;
  pointer-events: none;
  background: linear-gradient(90deg, #040715b8 0%, #050819ac 31%, transparent 59%);
}
.brand {
  display: inline-flex;
  align-items: center;
  vertical-align: top;
  gap: .58em;
  max-width: 100%;
  font-size: clamp(19px, 1.5vw, 28px);
  font-weight: 600;
  letter-spacing: .07em;
}
.brand span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.brand svg, .brand img {
  flex: none;
  width: 2em;
  height: 2em;
  object-fit: contain;
  filter: drop-shadow(0 0 10px #94beff66);
}
main {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: center;
  padding: 2rem 0;
}
footer, .links, .links button, .caption { display: flex; align-items: center; }
footer { justify-content: space-between; color: #bbcbe5; }
.links { flex-wrap: wrap; gap: .5em 1.6em; font-size: 14px; }
.links button { min-height: 40px; gap: .5em; }
.links button:hover, .links :deep(a:hover) { color: white; }
.caption { font: 12px Georgia, serif; letter-spacing: .24em; gap: 1.5em; }
.caption::after { content: ''; width: 4vw; height: 1px; background: linear-gradient(90deg, #a6bbdf, transparent); }
.astra :deep(a:focus-visible), .links button:focus-visible { outline: 2px solid #bdd8ff; outline-offset: 4px; }
@media (max-width: 800px), (orientation: portrait) {
  .astra {
    --hole-x: 50%;
    --hole-y: 30svh;
    --diameter: min(46vw, 24svh);
    --pad: clamp(16px, 3.5svh, 32px);
  }
  .brand { font-size: 17px; }
  main { align-items: center; padding: calc(45svh - var(--pad) - 34px) 0 1.5rem; }
  .with-form { --hole-y: 142px; --diameter: 120px; }
  .with-form::before { position: absolute; background: linear-gradient(transparent 170px, #05091bce 270px); }
  .with-form main { justify-content: flex-start; padding-top: calc(234px - var(--pad) - 34px); }
  .caption { display: none; }
  footer, .links { justify-content: center; }
}
@media (min-width: 801px) and (orientation: landscape) and (max-height: 680px) {
  .astra { --pad: 18px; }
  main { padding: 1rem 0; }
}
</style>
