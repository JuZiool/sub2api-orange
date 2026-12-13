<template>
  <div class="sky" aria-hidden="true">
    <i v-for="star in 6" :key="star" class="spark"></i>
    <div class="streak"></div>
    <div class="shadow-disc"></div>
    <div class="lens">
      <div class="photon-band"></div>
      <div class="plane"><div class="gas"></div></div>
      <div class="glint"></div>
    </div>
  </div>
</template>

<style scoped>
/* 三张独立纹理，共用一个星空底层。只动画合成属性，不轮询、不逐帧写 DOM。 */
.sky {
  position: fixed;
  inset: 0;
  z-index: -2;
  overflow: hidden;
  pointer-events: none;
  isolation: isolate;
  background: #060914 url('./assets/starfield.webp') 54% center / cover;
}
.shadow-disc, .lens {
  position: absolute;
  left: var(--hole-x, 72.6%);
  top: var(--hole-y, 46.5%);
  width: var(--diameter, min(23.7vw, 43vh));
  aspect-ratio: 1;
  translate: -50% -50%;
}
.shadow-disc {
  border-radius: 50%;
  background: #000;
  box-shadow: 0 0 5vw 2vw #010009d9;
}
.lens {
  transform: rotate(-16deg);
  mix-blend-mode: screen;
  animation: drift 23s ease-in-out infinite alternate;
}
.lens::before {
  content: '';
  position: absolute;
  inset: -88.77% -210%;
  background: url('./assets/horizon.webp') center / 100% 100% no-repeat;
}
.photon-band, .gas {
  position: absolute;
  inset: -34%;
  mix-blend-mode: screen;
  background: url('./assets/accretion.webp') center / contain no-repeat;
  animation: spin 9.8s linear infinite;
}
.photon-band::before {
  content: '';
  position: absolute;
  inset: 0;
  background: conic-gradient(transparent 5%, #ffd59d 9%, transparent 10% 26%, #8cbcff 36%, transparent 38% 69%, #b9eeff 80%, transparent 82%);
  mask-image: radial-gradient(closest-side, transparent 56%, #000 59.6%, transparent 63%);
}
.plane {
  position: absolute;
  inset: -150%;
  transform: translateY(.7%) scaleY(.12);
  mask-image: radial-gradient(ellipse 16% 60% at 50% 9%, transparent 64%, #000 99%);
  mix-blend-mode: screen;
}
.gas { inset: 0; animation-duration: 7.5s; }
.glint {
  position: absolute;
  left: -58%;
  top: 55%;
  width: 104%;
  height: 2.4%;
  background: radial-gradient(ellipse, #fff 0%, #ffcf9c9c 24%, transparent 71%);
  animation: pulse 3.8s ease-in-out infinite alternate;
}
.spark {
  position: absolute;
  width: 3px;
  height: 3px;
  border-radius: 50%;
  background: white;
  box-shadow: 0 0 5px 1px #a3cdff, 0 0 14px 3px #528effaa;
  animation: pulse 4s ease-in-out infinite alternate;
}
.spark::before, .spark::after {
  content: '';
  position: absolute;
  inset: -9px 1px;
  background: linear-gradient(transparent, #deedff, transparent);
}
.spark::before { transform: rotate(90deg) scaleY(.78); }
.spark:nth-of-type(1) { left: 13%; top: 24%; animation-delay: -1s; }
.spark:nth-of-type(2) { left: 47%; top: 15%; animation-delay: -2s; }
.spark:nth-of-type(3) { left: 49%; top: 75%; animation-delay: -3s; }
.spark:nth-of-type(4) { left: 82%; top: 14%; animation-duration: 2.8s; }
.spark:nth-of-type(5) { left: 92%; top: 57%; animation-delay: -6s; }
.spark:nth-of-type(6) { left: 29%; top: 81%; animation-delay: -2s; }
.streak {
  position: absolute;
  left: 38%;
  top: 13%;
  width: clamp(105px, 13vw, 260px);
  height: 1px;
  background: linear-gradient(90deg, #e9f4ff, #b9d6ff5e 25%, transparent);
  opacity: 0;
  animation: streak 15s linear infinite;
}
@keyframes drift { from { transform: rotate(-14deg); } to { transform: rotate(-19deg) scale(1.035); } }
@keyframes spin { to { transform: rotate(1turn); } }
@keyframes pulse { from { opacity: .34; transform: scale(.65); } to { opacity: 1; transform: scale(1.04); } }
@keyframes streak {
  0% { transform: rotate(-26deg) translateX(65%); opacity: 0; }
  3% { opacity: .95; }
  10%, 100% { transform: rotate(-26deg) translateX(-165%); opacity: 0; }
}
@media (max-width: 800px), (orientation: portrait) {
  .sky { position: absolute; background-position: 72% center; }
}
@media (prefers-reduced-motion: reduce) {
  .sky * { animation: none; }
}
</style>
