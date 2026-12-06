<script setup lang="ts">
import { computed } from 'vue'
import type { Phase, Player } from '@/types'

const props = defineProps<{
  players: Player[]
  youId: string
  phase: Phase
}>()

const rows = computed(() =>
  [...props.players].sort((a, b) => {
    if (b.total !== a.total) return b.total - a.total
    return a.name.localeCompare(b.name)
  }),
)
</script>

<template>
  <aside class="border-t border-[#c7d9ca] bg-[#e2eee6] lg:border-t-0 lg:border-l">
    <div class="px-5 py-6 sm:px-8 lg:px-5">
      <p class="eyebrow">The scoreboard</p>
      <h2 class="mt-1 font-serif text-3xl font-extrabold text-cream">Good company.</h2>
      <p class="mt-1 text-sm text-cream-dim">Running totals</p>
      <ol class="mt-5 space-y-2">
        <li
          v-for="(player, index) in rows"
          :key="player.seatId"
          class="flex items-center justify-between gap-3 rounded-xl border border-[#c7d9ca] px-3 py-3"
          :class="[
            player.seatId === youId ? 'bg-[#416f65] text-white' : 'bg-[#fffcf2] text-cream',
            player.connected ? '' : 'opacity-60',
          ]"
        >
          <span class="min-w-0 truncate">
            <span class="mr-2 text-sm font-bold tabular-nums" :class="player.seatId === youId ? 'text-[#d8eee0]' : 'text-[#719487]'">
              {{ String(index + 1).padStart(2, '0') }}
            </span>
            <span class="text-base font-semibold">{{ player.name }}</span>
            <span v-if="player.isAdmin" class="ml-2 text-xs font-bold tracking-wide uppercase" :class="player.seatId === youId ? 'text-[#d8eee0]' : 'text-[#416f65]'">Host</span>
            <span v-if="player.seatId === youId" class="ml-1 text-xs">(you)</span>
            <span
              v-if="phase === 'guessing' && player.locked"
              class="ml-2 text-xs tracking-wide uppercase"
              :class="player.seatId === youId ? 'text-[#f6dc94]' : 'text-gold'"
            >
              Locked
            </span>
          </span>
          <span class="font-serif text-xl font-black tabular-nums">{{ player.total }}</span>
        </li>
      </ol>
      <p v-if="rows.length === 0" class="mt-4 text-taupe">No players yet.</p>
    </div>
  </aside>
</template>
