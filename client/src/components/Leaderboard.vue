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
  <aside class="border-t border-cream/10 bg-panel lg:border-t-0 lg:border-l">
    <div class="px-5 py-6">
      <h2 class="font-serif text-2xl text-cream">Scores</h2>
      <p class="mt-1 text-sm text-taupe">Running totals</p>
      <ol class="mt-5 space-y-1">
        <li
          v-for="(player, index) in rows"
          :key="player.seatId"
          class="flex items-baseline justify-between gap-3 rounded-md px-3 py-2"
          :class="[
            player.seatId === youId ? 'bg-cream text-ink' : 'text-cream',
            player.connected ? '' : 'opacity-40',
          ]"
        >
          <span class="min-w-0 truncate">
            <span class="mr-2 text-sm text-taupe tabular-nums" :class="player.seatId === youId ? 'text-ink/50' : ''">
              {{ index + 1 }}
            </span>
            <span class="font-serif text-xl">{{ player.name }}</span>
            <span
              v-if="phase === 'guessing' && player.locked"
              class="ml-2 text-xs tracking-wide uppercase"
              :class="player.seatId === youId ? 'text-ink/60' : 'text-gold'"
            >
              Locked
            </span>
          </span>
          <span class="text-xl tabular-nums">{{ player.total }}</span>
        </li>
      </ol>
      <p v-if="rows.length === 0" class="mt-4 text-taupe">No players yet.</p>
    </div>
  </aside>
</template>
