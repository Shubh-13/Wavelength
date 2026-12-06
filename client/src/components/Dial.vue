<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'

interface Marker {
  seatId: string
  angle: number
  self: boolean
}

const props = defineProps<{
  left: string
  right: string
  target: number | null
  activeAngle: number | null
  canDrag: boolean
  markers: Marker[]
}>()

const emit = defineEmits<{
  move: [angle: number]
}>()

const CX = 320
const CY = 292
const OUTER = 258
const TRACK = 232

const svgEl = ref<SVGSVGElement | null>(null)
const patternId = useId()
const dragging = ref(false)
const dragAngle = ref<number | null>(null)

watch(
  () => props.canDrag,
  (ok) => {
    if (!ok) dragging.value = false
  },
)

const shownAngle = computed(() => (dragging.value ? dragAngle.value : props.activeAngle))

function point(angle: number, radius: number) {
  const theta = Math.PI * (1 - clamp01(angle))
  return {
    x: CX + radius * Math.cos(theta),
    y: CY - radius * Math.sin(theta),
  }
}

function fmt(value: number) {
  return value.toFixed(2)
}

function pie(start: number, end: number, radius: number) {
  const a = clamp01(start)
  const b = clamp01(end)
  if (b - a < 0.0005) return ''
  const p0 = point(a, radius)
  const p1 = point(b, radius)
  if (b - a > 0.499) {
    const mid = point((a + b) / 2, radius)
    return `M ${fmt(CX)} ${fmt(CY)} L ${fmt(p0.x)} ${fmt(p0.y)} A ${radius} ${radius} 0 0 1 ${fmt(mid.x)} ${fmt(mid.y)} A ${radius} ${radius} 0 0 1 ${fmt(p1.x)} ${fmt(p1.y)} Z`
  }
  return `M ${fmt(CX)} ${fmt(CY)} L ${fmt(p0.x)} ${fmt(p0.y)} A ${radius} ${radius} 0 0 1 ${fmt(p1.x)} ${fmt(p1.y)} Z`
}

const face = computed(() => pie(0, 1, OUTER))
const track = computed(() => pie(0, 1, TRACK))

/** Half-widths in the same 0..1 space as the server: 2pts, then 3pts, then 4pts on top. */
const wedges = computed(() => {
  const target = props.target
  if (target == null) return []
  const bands = [
    { half: 0.18, color: '#79b5a7', pattern: `${patternId}-stripes` },
    { half: 0.1, color: '#ec9375', pattern: `${patternId}-dots` },
    { half: 0.04, color: '#f5cb5c', pattern: `${patternId}-crosses` },
  ]
  return bands.flatMap((band) => {
    const d = pie(target - band.half, target + band.half, TRACK)
    return d ? [{ d, color: band.color, pattern: band.pattern }] : []
  })
})

const ticks = computed(() => {
  const marks = []
  for (let i = 0; i <= 36; i += 1) {
    const angle = i / 36
    const major = i % 6 === 0
    const outer = point(angle, OUTER - 8)
    const inner = point(angle, OUTER - (major ? 28 : 18))
    marks.push({
      key: i,
      x1: inner.x,
      y1: inner.y,
      x2: outer.x,
      y2: outer.y,
      major,
    })
  }
  return marks
})

const rim = computed(() => {
  const left = point(0, OUTER)
  const mid = point(0.5, OUTER)
  const right = point(1, OUTER)
  return `M ${fmt(left.x)} ${fmt(left.y)} A ${OUTER} ${OUTER} 0 0 1 ${fmt(mid.x)} ${fmt(mid.y)} A ${OUTER} ${OUTER} 0 0 1 ${fmt(right.x)} ${fmt(right.y)}`
})

function markerColor(self: boolean, index: number) {
  if (self) return '#1c1915'
  const palette = ['#3f3428', '#6b4423', '#23423c', '#5c2a32', '#243044', '#4a4324']
  return palette[index % palette.length] ?? '#1c1915'
}

const drawnMarkers = computed(() =>
  props.markers.map((marker, index) => {
    const tip = point(marker.angle, TRACK - 16)
    return {
      seatId: marker.seatId,
      x: tip.x,
      y: tip.y,
      self: marker.self,
      color: markerColor(marker.self, index),
      width: marker.self ? 3.5 : 2,
    }
  }),
)

const activeTip = computed(() => {
  const angle = shownAngle.value
  if (angle == null) return null
  return point(angle, TRACK - 12)
})

function clamp01(value: number) {
  return Math.min(1, Math.max(0, value))
}

function angleFromEvent(event: PointerEvent) {
  const svg = svgEl.value
  if (!svg) return null
  const rect = svg.getBoundingClientRect()
  if (rect.width === 0 || rect.height === 0) return null
  const x = ((event.clientX - rect.left) / rect.width) * 640
  const y = ((event.clientY - rect.top) / rect.height) * 380
  const dx = x - CX
  const dy = y - CY
  if (dx * dx + dy * dy < 36) return null
  let theta = Math.atan2(-dy, dx)
  if (theta < 0) theta = dx < 0 ? Math.PI : 0
  if (theta > Math.PI) theta = Math.PI
  return clamp01(1 - theta / Math.PI)
}

function applyPointer(event: PointerEvent) {
  if (!props.canDrag) return
  const angle = angleFromEvent(event)
  if (angle == null) return
  dragAngle.value = angle
  emit('move', angle)
}

function onPointerDown(event: PointerEvent) {
  if (!props.canDrag) return
  dragging.value = true
  try {
    svgEl.value?.setPointerCapture(event.pointerId)
  } catch {
    // Pointer capture is unavailable for some synthetic events. The angle still updates.
  }
  applyPointer(event)
}

function onPointerMove(event: PointerEvent) {
  if (!dragging.value) return
  applyPointer(event)
}

function onPointerUp(event: PointerEvent) {
  if (!dragging.value) return
  applyPointer(event)
  dragging.value = false
}
</script>

<template>
  <div class="mx-auto w-full max-w-3xl select-none">
    <div class="overflow-hidden rounded-[1.5rem] border border-[#d5c9ab] bg-[#fffcf2] px-1 pt-3 shadow-[0_4px_0_#e4d7ba] sm:px-5 sm:pt-5">
      <div class="relative">
      <svg
      ref="svgEl"
      viewBox="0 0 640 380"
      class="w-full touch-none"
      :class="canDrag ? (dragging ? 'cursor-grabbing' : 'cursor-grab') : 'cursor-default'"
      role="img"
      :aria-label="`Dial from ${left || 'left'} to ${right || 'right'}. ${target == null ? 'Scoring bands are hidden.' : 'Scoring bands are visible.'}`"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="onPointerUp"
    >
      <defs>
        <pattern :id="`${patternId}-stripes`" width="12" height="12" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
          <line x1="0" y1="0" x2="0" y2="12" stroke="#244b45" stroke-width="2" opacity=".3" />
        </pattern>
        <pattern :id="`${patternId}-dots`" width="12" height="12" patternUnits="userSpaceOnUse">
          <circle cx="6" cy="6" r="1.8" fill="#713b31" opacity=".45" />
        </pattern>
        <pattern :id="`${patternId}-crosses`" width="14" height="14" patternUnits="userSpaceOnUse">
          <path d="M 4 7 H 10 M 7 4 V 10" stroke="#6b5422" stroke-width="1.5" opacity=".45" />
        </pattern>
      </defs>
      <path :d="face" fill="#f8efdc" />
      <path :d="track" fill="#d8e5d9" />
      <template v-for="(wedge, index) in wedges" :key="index">
        <path :d="wedge.d" :fill="wedge.color" />
        <path :d="wedge.d" :fill="`url(#${wedge.pattern})`" />
      </template>
      <path :d="rim" fill="none" stroke="#638d82" stroke-width="4" />
      <line
        :x1="point(0, OUTER).x"
        :y1="point(0, OUTER).y"
        :x2="point(1, OUTER).x"
        :y2="point(1, OUTER).y"
        stroke="#638d82"
        stroke-width="4"
      />
      <line
        v-for="tick in ticks"
        :key="tick.key"
        :x1="tick.x1"
        :y1="tick.y1"
        :x2="tick.x2"
        :y2="tick.y2"
        stroke="#263d3b"
        :stroke-width="tick.major ? 2 : 1"
        stroke-linecap="round"
        opacity="0.55"
      />
      <template v-for="marker in drawnMarkers" :key="marker.seatId">
        <line
          :x1="CX"
          :y1="CY"
          :x2="marker.x"
          :y2="marker.y"
          stroke="#fffcf2"
          :stroke-width="marker.width + 2.5"
          stroke-linecap="round"
        />
        <line
          :x1="CX"
          :y1="CY"
          :x2="marker.x"
          :y2="marker.y"
          :stroke="marker.color"
          :stroke-width="marker.width"
          stroke-linecap="round"
        />
      </template>
      <template v-if="activeTip">
        <line
          :x1="CX"
          :y1="CY"
          :x2="activeTip.x"
          :y2="activeTip.y"
          stroke="#fffcf2"
          stroke-width="8"
          stroke-linecap="round"
        />
        <line
          :x1="CX"
          :y1="CY"
          :x2="activeTip.x"
          :y2="activeTip.y"
          stroke="#263d3b"
          stroke-width="4"
          stroke-linecap="round"
        />
      </template>
      <circle :cx="CX" :cy="CY" r="16" fill="#fffcf2" stroke="#638d82" stroke-width="3" />
      <circle :cx="CX" :cy="CY" r="5" fill="#263d3b" />
      </svg>
      <div class="pointer-events-none absolute inset-x-3 top-[81%] flex items-start justify-between gap-16 sm:inset-x-5 sm:gap-24">
        <p class="max-w-[42%] break-words text-left text-lg leading-tight font-semibold text-cream sm:text-2xl">{{ left || '—' }}</p>
        <p class="max-w-[42%] break-words text-right text-lg leading-tight font-semibold text-cream sm:text-2xl">{{ right || '—' }}</p>
      </div>
      <div class="pointer-events-none absolute inset-x-0 bottom-1 flex items-center justify-center gap-2 text-xs font-semibold text-cream sm:bottom-2 sm:gap-3 sm:text-sm" aria-label="Score key">
        <span class="flex items-center gap-1"><span class="score-swatch score-swatch-two" aria-hidden="true"></span>2</span>
        <span class="flex items-center gap-1"><span class="score-swatch score-swatch-three" aria-hidden="true"></span>3</span>
        <span class="flex items-center gap-1"><span class="score-swatch score-swatch-four" aria-hidden="true"></span>4</span>
      </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.score-swatch {
  display: inline-block;
  width: 1.15rem;
  height: 1.15rem;
  border: 1px solid #45645c;
  border-radius: 0.3rem;
}
.score-swatch-two {
  background: repeating-linear-gradient(45deg, transparent 0 4px, #244b4560 4px 5px), #79b5a7;
}
.score-swatch-three {
  background: radial-gradient(circle, #713b3170 1.5px, transparent 2px) 0 0 / 6px 6px, #ec9375;
}
.score-swatch-four {
  background: linear-gradient(#6b542270, #6b542270) center / 2px 6px no-repeat,
    linear-gradient(#6b542270, #6b542270) center / 6px 2px no-repeat, #f5cb5c;
}
</style>
