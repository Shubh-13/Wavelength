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
  <main class="mx-auto flex w-full max-w-5xl flex-1 flex-col px-6 py-10">
    <div class="flex items-center justify-between gap-4">
      <p class="font-serif text-3xl text-cream">Wavelength</p>
      <RouterLink to="/sets" class="rounded-full border border-cream/20 px-4 py-2 text-sm text-cream">
        Question sets
      </RouterLink>
    </div>

    <div class="mt-16 max-w-2xl">
      <h1 class="font-serif text-6xl leading-none text-cream sm:text-7xl">Wavelength</h1>
      <p class="mt-4 max-w-md text-lg text-cream-dim">
        One player gives a clue. Everyone else finds where it sits.
      </p>
    </div>

    <form class="mt-10 grid gap-6 lg:grid-cols-2" @submit.prevent>
      <label class="lg:col-span-2 block max-w-md">
        <span class="mb-2 block text-sm tracking-wide text-taupe uppercase">Display name</span>
        <input
          v-model="name"
          maxlength="40"
          autocomplete="nickname"
          class="w-full rounded-lg border border-cream/15 bg-panel px-4 py-3 text-lg text-cream"
          placeholder="Your name"
        />
      </label>

      <section class="rounded-2xl border border-cream/10 bg-panel p-6">
        <h2 class="font-serif text-3xl">Host a room</h2>
        <p class="mt-2 text-sm text-cream-dim">Pick a saved set. You will be the host.</p>
        <p v-if="loadingSets" class="mt-4 text-taupe">Loading sets…</p>
        <p v-else-if="loadError" class="mt-4 text-coral">{{ loadError }}</p>
        <p v-else-if="sets.length === 0" class="mt-4 text-cream-dim">
          No sets yet.
          <RouterLink to="/sets" class="text-gold underline decoration-gold/40">Create one</RouterLink>.
        </p>
        <label v-else class="mt-4 block">
          <span class="mb-2 block text-sm tracking-wide text-taupe uppercase">Question set</span>
          <select v-model="setId" class="w-full rounded-lg border border-cream/15 bg-ink px-3 py-3 text-cream">
            <option v-for="set in sets" :key="set.id" :value="set.id">
              {{ set.name }} ({{ set.questions.length }})
            </option>
          </select>
        </label>
        <button
          type="button"
          class="mt-5 rounded-full bg-cream px-5 py-2.5 font-medium text-ink disabled:opacity-40"
          :disabled="!canHost"
          @click="host"
        >
          {{ pending ? 'Opening…' : 'Create room' }}
        </button>
      </section>

      <section class="rounded-2xl border border-cream/10 bg-panel p-6">
        <h2 class="font-serif text-3xl">Join a room</h2>
        <p class="mt-2 text-sm text-cream-dim">Use the four-character code from the host.</p>
        <label class="mt-4 block">
          <span class="mb-2 block text-sm tracking-wide text-taupe uppercase">Room code</span>
          <input
            :value="code"
            maxlength="4"
            autocapitalize="characters"
            autocomplete="off"
            spellcheck="false"
            class="w-full rounded-lg border border-cream/15 bg-ink px-3 py-3 text-center font-serif text-4xl tracking-[0.35em] text-cream uppercase"
            @input="onCode"
          />
        </label>
        <button
          type="button"
          class="mt-5 rounded-full bg-cream px-5 py-2.5 font-medium text-ink disabled:opacity-40"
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
