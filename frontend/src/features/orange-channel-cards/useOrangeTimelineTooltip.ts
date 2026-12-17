import { computed, onBeforeUnmount, shallowRef, watch, type ComputedRef } from 'vue'
import { createSharedComposable } from '@vueuse/core'
import type { OrangeTimelineSlot } from './orangeChannelCardsFormat'

// 分组和模型抽屉共用一个活动格，最后一条时间轴卸载时释放。
const useActiveSlot = createSharedComposable(() => shallowRef<{
  owner: symbol
  anchor: HTMLElement
  start: string
  tapped: boolean
} | null>(null))

export function useOrangeTimelineTooltip(slots: ComputedRef<OrangeTimelineSlot[]>) {
  const active = useActiveSlot()
  const owner = Symbol()
  const current = computed(() => active.value?.owner === owner ? active.value : null)
  const selected = computed(() => current.value && slots.value.find(slot => slot.start === current.value?.start))
  let timer: number | undefined

  function close() {
    window.clearTimeout(timer)
    if (current.value) active.value = null
  }

  function open(event: Event, slot: OrangeTimelineSlot, tapped = false) {
    window.clearTimeout(timer)
    active.value = { owner, anchor: event.currentTarget as HTMLElement, start: slot.start, tapped }
  }

  function enter(event: PointerEvent, slot: OrangeTimelineSlot) {
    if (event.pointerType !== 'touch') open(event, slot)
  }

  function leave(event: PointerEvent) {
    if (event.pointerType === 'touch' || event.currentTarget !== current.value?.anchor) return
    // 跨过格间空隙时复用浮层，避免每格都重播入场动画。
    timer = window.setTimeout(close, 70)
  }

  function click(event: MouseEvent, slot: OrangeTimelineSlot) {
    // 触屏首次点击前浏览器可能先触发 focus，只有第二次点按才收起。
    if (current.value?.tapped && current.value.anchor === event.currentTarget) close()
    else open(event, slot, true)
  }

  function blur(event: FocusEvent) {
    if (event.currentTarget === current.value?.anchor) close()
  }

  watch(slots, () => {
    if (current.value && !selected.value) close()
  })
  onBeforeUnmount(close)
  return { current, selected, enter, leave, open, click, blur, close }
}
