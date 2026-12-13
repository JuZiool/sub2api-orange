<template>
  <AstraFrame auth :site-name="siteName" :site-logo="siteLogo">
    <div class="access">
      <slot />
      <div class="switch-account"><slot name="footer" /></div>
    </div>
  </AstraFrame>
</template>

<script setup lang="ts">
import AstraFrame from './AstraFrame.vue'

defineProps<{ siteName: string; siteLogo: string }>()
</script>

<style scoped>
/* 局部深色变量作用于原生表单插槽，不改变 html 主题或传送到 body 的对话框。 */
.access {
  --bp-text: #f2f6ff;
  --bp-text-soft: #e1eaff;
  --bp-muted: #bcc9e0;
  --bp-faint: #96a7c2;
  --bp-accent: #b7d5ff;
  --bp-line: #46556e;
  --bp-line-soft: #344057;
  --bp-input: #111a30ed;
  --bp-panel: #131d34;
  --bp-raised: #1c2a46;
  width: min(38vw, 410px);
  min-width: 330px;
  overflow-wrap: anywhere;
}
.access :deep(h2) {
  font: 500 clamp(32px, 2.8vw, 48px)/1.3 var(--serif);
  letter-spacing: .06em;
  text-align: left;
  color: #f4f7ff;
}
.access :deep(h2 + p) { text-align: left; color: #bcc9e0; }
.access :deep(.input-label) { font-size: 14px; color: #dce7fa; }
.access :deep(.input) {
  background: var(--bp-input);
  color: var(--bp-text);
  border: 1px solid var(--bp-line);
  border-radius: 10px;
  min-height: 48px;
  font-size: 16px;
}
.access :deep(.input::placeholder) { color: var(--bp-faint); font-size: 14px; }
.access :deep(.input:focus) { border-color: #9bbaff; box-shadow: 0 0 0 3px #8abaff26; }
.access :deep(.input.input-error) { border-color: #fe8b99; }
.access :deep(form .btn-primary) {
  min-height: 48px;
  border-radius: 10px;
  background: linear-gradient(110deg, #eff4ff, #bdd4ff);
  color: #101c34;
  border: 1px solid #eef4ff;
  box-shadow: 0 5px 28px #799dff24;
  font-weight: 600;
  letter-spacing: .08em;
}
.access :deep(form .btn-primary:hover) { background: #f4f8ff; box-shadow: 0 5px 28px #799dff42; }
.access :deep(form .btn-primary svg) { color: inherit; }
.access :deep(a) { color: #bdd7ff; }
.access :deep(a:hover) { color: white; text-decoration: underline; }
.switch-account { font-size: 14px; text-align: center; }
.switch-account:not(:empty) { margin-top: 1.5rem; }
@media (max-width: 800px), (orientation: portrait) {
  .access { width: min(100%, 420px); min-width: 0; }
  .access :deep(h2) { font-size: 29px; }
}
</style>
