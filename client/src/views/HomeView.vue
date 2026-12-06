<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import { listSets } from '@/lib/api'
import { loadDisplayName, saveDisplayName } from '@/lib/session'
import { useGameStore } from '@/stores/game'
import type { QuestionSet } from '@/types'

const route = useRoute()
const game = useGameStore()
const { pending } = storeToRefs(game)

const name = ref(loadDisplayName())
const sets = ref<QuestionSet[]>([])
const setId = ref('')
const code = ref('')
const loadError = ref<string | null>(null)
const formError = ref<string | null>(null)
const loadingSets = ref(true)

const queryCode = route.query.code
if (typeof queryCode === 'string') {
  code.value = queryCode.toUpperCase().replace(/\s+/g, '').slice(0, 4)
}

onMounted(async () => {
  try {
    const data = await listSets()
    sets.value = data.sets
    const first = data.sets[0]
    if (first) setId.value = first.id
  } catch (error) {
    loadError.value = error instanceof Error ? error.message : 'Could not load question sets'
  } finally {
    loadingSets.value = false
  }
})

const canHost = computed(() => name.value.trim().length > 0 && setId.value !== '' && !pending.value)
const canJoin = computed(() => name.value.trim().length > 0 && code.value.length === 4 && !pending.value)

function rememberName() {
  const display = name.value.trim()
  if (!display) {
    formError.value = 'Enter a display name.'
    return null
  }
  saveDisplayName(display)
  return display
}

function host() {
  formError.value = null
  const display = rememberName()
  if (!display) return
  if (!setId.value) {
    formError.value = 'Choose a question set.'
    return
  }
  game.createRoom(display, setId.value)
}

function join() {
  formError.value = null
  const display = rememberName()
  if (!display) return
  if (code.value.length !== 4) {
    formError.value = 'Enter the 4-character room code.'
    return
  }
  game.joinRoom(code.value, display)
}

function onCode(event: Event) {
  const target = event.target
  if (!(target instanceof HTMLInputElement)) return
  code.value = target.value.toUpperCase().replace(/\s+/g, '').slice(0, 4)
}
</script>

<template>
  <main class="mx-auto flex w-full max-w-6xl flex-1 flex-col px-5 py-6 sm:px-8 sm:py-8">
    <div class="flex items-center justify-between gap-4">
      <p class="flex items-center gap-2 font-serif text-xl font-black tracking-tight text-cream sm:text-2xl"><span class="brand-mark">w</span> wavelength</p>
      <RouterLink to="/sets" class="rounded-full border border-cream/25 bg-panel px-4 py-2 text-sm font-semibold text-cream hover:bg-[#e2eee6]">
        Question library <span aria-hidden="true">↗</span>
      </RouterLink>
    </div>

    <div class="relative mt-8 overflow-hidden rounded-[2rem] bg-[#bdd8ca] px-6 py-9 sm:mt-12 sm:px-10 sm:py-12">
      <div class="relative z-10 max-w-xl">
        <p class="eyebrow">A little game of big guesses</p>
        <h1 class="mt-3 font-serif text-5xl leading-[1.02] font-black tracking-tight text-cream sm:text-7xl">Get on the same wavelength.</h1>
        <p class="mt-4 max-w-md text-lg leading-relaxed text-[#3d5a53]">
          One player gives a clue. Everyone else finds where it sits. Gather your people and give it a spin.
        </p>
      </div>
      <div aria-hidden="true" class="pointer-events-none absolute -right-10 -bottom-28 hidden h-72 w-72 rounded-full border-[28px] border-[#f5cb5c] bg-[#ec9375] shadow-[inset_0_0_0_25px_#79b5a7] sm:block"></div>
      <div aria-hidden="true" class="absolute top-8 right-12 hidden font-serif text-5xl font-black text-[#f9f1dc] lg:block">✳</div>
    </div>

    <form class="mt-8 grid gap-5 lg:grid-cols-2" @submit.prevent>
      <label class="block max-w-md lg:col-span-2">
        <span class="mb-2 block text-sm font-semibold text-cream">First, what should we call you?</span>
        <input
          v-model="name"
          maxlength="40"
          autocomplete="nickname"
          class="w-full rounded-xl border border-cream/25 bg-panel px-4 py-3 text-lg text-cream placeholder:text-taupe"
          placeholder="Your name"
        />
      </label>

      <section class="game-card p-6 sm:p-7">
        <p class="eyebrow">Start something good</p>
        <h2 class="mt-2 font-serif text-3xl font-extrabold">Host a room</h2>
        <p class="mt-2 text-cream-dim">Pick a question set and invite your friends.</p>
        <p v-if="loadingSets" class="mt-4 text-taupe">Loading sets…</p>
        <p v-else-if="loadError" class="mt-4 text-coral">{{ loadError }}</p>
        <p v-else-if="sets.length === 0" class="mt-4 text-cream-dim">
          No sets yet.
          <RouterLink to="/sets" class="text-gold underline decoration-gold/40">Create one</RouterLink>.
        </p>
        <label v-else class="mt-4 block">
          <span class="mb-2 block text-sm font-semibold text-cream">Question set</span>
          <select v-model="setId" class="w-full rounded-xl border border-cream/25 bg-ink px-3 py-3 text-cream">
            <option v-for="set in sets" :key="set.id" :value="set.id">
              {{ set.name }} ({{ set.questions.length }})
            </option>
          </select>
        </label>
        <button
          type="button"
          class="mt-5 rounded-full bg-[#416f65] px-6 py-3 font-semibold text-white hover:bg-[#315b52] disabled:opacity-40"
          :disabled="!canHost"
          @click="host"
        >
          {{ pending ? 'Opening…' : 'Create room' }}
        </button>
      </section>

      <section class="game-card p-6 sm:p-7">
        <p class="eyebrow">Come on in</p>
        <h2 class="mt-2 font-serif text-3xl font-extrabold">Join a room</h2>
        <p class="mt-2 text-cream-dim">Use the four-character code from the host.</p>
        <label class="mt-4 block">
          <span class="mb-2 block text-sm font-semibold text-cream">Room code</span>
          <input
            :value="code"
            maxlength="4"
            autocapitalize="characters"
            autocomplete="off"
            spellcheck="false"
            class="w-full rounded-xl border border-cream/25 bg-ink px-3 py-3 text-center font-serif text-3xl font-extrabold tracking-[0.35em] text-cream uppercase"
            @input="onCode"
          />
        </label>
        <button
          type="button"
          class="mt-5 rounded-full bg-[#416f65] px-6 py-3 font-semibold text-white hover:bg-[#315b52] disabled:opacity-40"
          :disabled="!canJoin"
          @click="join"
        >
          {{ pending ? 'Joining…' : 'Join room' }}
        </button>
      </section>
    </form>

    <p v-if="formError" class="mt-4 text-coral" role="status">{{ formError }}</p>
  </main>
</template>
