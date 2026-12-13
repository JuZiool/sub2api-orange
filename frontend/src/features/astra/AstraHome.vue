<template>
  <AstraFrame :site-name="siteName" :site-logo="siteLogo">
    <div class="intro">
      <div class="eyebrow" aria-hidden="true"><i></i>AD ASTRA</div>
      <h1>{{ t('orangeAstra.title') }}</h1>
      <p>{{ t('orangeAstra.subtitle') }}</p>
      <router-link class="enter" :to="destination" :aria-label="`${t('orangeAstra.embark')} · ${t(destination === '/login' ? 'home.login' : 'home.goToDashboard')}`">
        <svg class="compass" viewBox="0 0 44 44" fill="none" aria-hidden="true">
          <circle cx="22" cy="22" r="18" stroke="currentColor" stroke-opacity=".42" stroke-width=".9" />
          <path d="M5.7 29.6A18 18 0 0 1 29.6 5.7M38.3 14.4A18 18 0 0 1 14.4 38.3" stroke="currentColor" stroke-linecap="round" />
          <path d="M22 8C23.4 19.6 24.2 20.5 33.7 22 24.2 23.4 23.4 24.4 22 36 20.6 24.4 19.8 23.4 10.3 22 19.8 20.5 20.6 19.6 22 8Z" fill="currentColor" />
          <circle cx="34.7" cy="9.3" r="1.65" fill="currentColor" />
        </svg>
        <span>{{ t('orangeAstra.embark') }}</span>
        <svg class="ray" viewBox="0 0 76 16" fill="none" stroke="currentColor" stroke-width="1" stroke-linecap="round" aria-hidden="true">
          <path d="M1 8h71M65 2l8 6-8 6" />
        </svg>
      </router-link>
    </div>
    <template #links>
      <router-link v-if="destination === '/login' && app.cachedPublicSettings?.registration_enabled" to="/register">{{ t('auth.signUp') }}</router-link>
      <a v-if="docs" :href="docs" target="_blank" rel="noopener noreferrer">{{ t('home.docs') }}</a>
      <router-link v-if="showPlaza" to="/model-plaza">{{ t('nav.modelPlaza') }}</router-link>
    </template>
  </AstraFrame>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores'
import AstraFrame from './AstraFrame.vue'

defineProps<{ siteName: string; siteLogo: string; destination: string; docs: string; showPlaza: boolean }>()
const { t } = useI18n()
const app = useAppStore()
</script>

<style scoped>
.intro { max-width: 41vw; }
.eyebrow {
  display: flex;
  align-items: center;
  gap: 1.28em;
  font: 400 clamp(12px, 1.02vw, 19px)/1.4 Georgia, serif;
  letter-spacing: .48em;
  color: #c2d9ff;
}
.eyebrow i { position: relative; width: 4em; height: 1px; background: linear-gradient(90deg, #d4e8ff, #9cc9ff73); }
.eyebrow i::before {
  content: '';
  position: absolute;
  width: 1.35em;
  height: 1.35em;
  transform: translate(-15%, -50%);
  background: #e4f4ff;
  clip-path: polygon(50% 0, 60% 40%, 100% 50%, 60% 60%, 50% 100%, 40% 60%, 0 50%, 40% 40%);
}
.intro h1 {
  font: 500 min(5.42vw, 11vh, 128px)/1.28 var(--serif);
  letter-spacing: .065em;
  margin: .29em 0 .30em -.04em;
  text-wrap: balance;
  color: #f6f9ff;
  background: linear-gradient(171deg, white 25%, #f1f6ff 60%, #a0c3ff);
  background-clip: text;
  -webkit-text-fill-color: transparent;
  filter: drop-shadow(0 2px 16px #73a3ff2b);
}
.intro p { font-size: clamp(14px, 1.26vw, 23px); line-height: 1.8; letter-spacing: .12em; color: #c2cde4; }
.intro:lang(en) h1 { font-family: Georgia, serif; line-height: 1.1; letter-spacing: -.025em; }
.intro:lang(en) p { letter-spacing: .025em; }
.enter {
  display: inline-flex;
  align-items: center;
  gap: .76em;
  min-height: 46px;
  margin-top: clamp(26px, 4.6vh, 60px);
  color: #e4efff;
  font: 500 clamp(18px, 1.42vw, 26px)/1.4 var(--serif);
  text-shadow: 0 0 15px #90b9ff88;
}
.enter span { letter-spacing: .28em; margin-right: -.28em; }
.compass { width: 2em; color: #d3e4ff; filter: drop-shadow(0 0 6px #82b5ff8c); }
.ray { width: 3.4em; color: #a9c5ef; }
@media (prefers-reduced-motion: no-preference) {
  .compass, .ray { transition: transform .55s, color .35s; }
  .enter:is(:hover, :focus-visible) .compass { transform: rotate(90deg); color: #ffe3bd; }
  .enter:is(:hover, :focus-visible) .ray { transform: translateX(.44em); color: white; }
}
@media (max-width: 800px), (orientation: portrait) {
  .intro { max-width: 100%; text-align: center; }
  .eyebrow { font-size: 11px; justify-content: center; }
  .eyebrow i::before { display: none; }
  .eyebrow::after { content: ''; height: 1px; width: 4em; background: linear-gradient(90deg, #9cc9ff73, #d4e8ff); }
  .intro h1 { font-size: min(12.35vw, 6.6svh); margin: .34em 0 .36em .06em; }
  .intro p { font-size: clamp(13px, 3.6vw, 20px); letter-spacing: .07em; }
  .enter { margin-top: clamp(15px, 3.2svh, 36px); }
}
</style>
