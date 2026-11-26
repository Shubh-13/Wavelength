<script setup lang="ts">
import { storeToRefs } from 'pinia'
import { useGameStore } from '@/stores/game'

const game = useGameStore()
const { error } = storeToRefs(game)
</script>

<template>
  <div class="flex min-h-dvh flex-col bg-ink font-sans text-cream">
    <div
      v-if="error"
      role="alert"
      class="flex items-start justify-between gap-4 border-b border-coral/40 bg-coral/15 px-5 py-3 text-cream"
    >
      <p>{{ error }}</p>
      <button type="button" class="shrink-0 underline decoration-cream/40" @click="game.dismissError()">
        Dismiss
      </button>
    </div>
    <RouterView class="flex min-h-0 flex-1 flex-col" />
  </div>
</template>
