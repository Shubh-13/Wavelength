<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { createSet, deleteSet, duplicateSet, listSets, updateSet } from '@/lib/api'
import QuestionEditor from '@/components/QuestionEditor.vue'
import type { Pole, QuestionSet } from '@/types'

const sets = ref<QuestionSet[]>([])
const selectedId = ref<string | null>(null)
const draftName = ref('')
const draftQuestions = ref<Pole[]>([])
const newName = ref('')
const loading = ref(true)
const busy = ref(false)
const error = ref<string | null>(null)

const selected = computed(() => sets.value.find((set) => set.id === selectedId.value) ?? null)

const dirty = computed(() => {
  const set = selected.value
  if (!set) return false
  if (draftName.value.trim() !== set.name) return true
  const saved = set.questions.map((question) => ({ left: question.left, right: question.right }))
  return JSON.stringify(saved) !== JSON.stringify(draftQuestions.value)
})

const invalidQuestions = computed(() =>
  draftQuestions.value.some((question) => question.left.trim() === '' || question.right.trim() === ''),
)

function select(id: string) {
  const set = sets.value.find((item) => item.id === id)
  if (!set) return
  selectedId.value = set.id
  draftName.value = set.name
  draftQuestions.value = set.questions.map((question) => ({ left: question.left, right: question.right }))
}

function requestSelect(id: string) {
  if (id === selectedId.value) return
  if (dirty.value && !window.confirm('Discard unsaved edits to this set?')) return
  select(id)
}

async function load(preferId?: string) {
  const data = await listSets()
  sets.value = data.sets
  const wanted = preferId ?? selectedId.value
  const match = data.sets.find((set) => set.id === wanted) ?? data.sets[0]
  if (match) select(match.id)
  else {
    selectedId.value = null
    draftName.value = ''
    draftQuestions.value = []
  }
}

onMounted(async () => {
  try {
    await load()
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Could not load question sets'
  } finally {
    loading.value = false
  }
})

async function run(action: () => Promise<void>) {
  busy.value = true
  error.value = null
  try {
    await action()
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Request failed'
  } finally {
    busy.value = false
  }
}

function onCreate() {
  const name = newName.value.trim()
  if (!name) {
    error.value = 'Name the set before creating it.'
    return
  }
  void run(async () => {
    const created = await createSet({ name, questions: [] })
    newName.value = ''
    await load(created.id)
  })
}

function onSave() {
  const set = selected.value
  if (!set) return
  const name = draftName.value.trim()
  if (!name) {
    error.value = 'The set needs a name.'
    return
  }
  if (invalidQuestions.value) {
    error.value = 'Every question needs a left and a right pole.'
    return
  }
  const questions = draftQuestions.value.map((question) => ({
    left: question.left.trim(),
    right: question.right.trim(),
  }))
  void run(async () => {
    const updated = await updateSet(set.id, { name, questions })
    await load(updated.id)
  })
}

function onDuplicate(id: string) {
  void run(async () => {
    const copy = await duplicateSet(id)
    await load(copy.id)
  })
}

function onDelete(id: string, name: string) {
  if (!window.confirm(`Delete “${name}”?`)) return
  void run(async () => {
    await deleteSet(id)
    if (selectedId.value === id) selectedId.value = null
    await load()
  })
}
</script>

<template>
  <main class="mx-auto flex w-full max-w-6xl flex-1 flex-col px-5 py-6 sm:px-8 sm:py-8">
    <div class="flex items-center justify-between gap-4">
      <RouterLink to="/" class="flex items-center gap-2 font-serif text-xl font-black tracking-tight text-cream sm:text-2xl"><span class="brand-mark">w</span> wavelength</RouterLink>
      <RouterLink to="/" class="rounded-full border border-cream/25 bg-panel px-4 py-2 text-sm font-semibold text-cream hover:bg-[#e2eee6]">← Back home</RouterLink>
    </div>
    <p class="eyebrow mt-12">Make it your own</p>
    <h1 class="mt-2 font-serif text-4xl font-black tracking-tight sm:text-5xl">Question library</h1>
    <p class="mt-3 max-w-xl text-lg text-cream-dim">
      Poles for the dial. Saving here updates the library. A room keeps its own copy.
    </p>
    <p v-if="error" class="mt-4 text-coral" role="alert">{{ error }}</p>
    <p v-if="loading" class="mt-8 text-taupe">Loading sets…</p>

    <div v-else class="mt-8 grid gap-6 lg:grid-cols-[18rem_minmax(0,1fr)]">
      <section class="game-card h-fit p-5">
        <h2 class="mb-4 font-serif text-xl font-extrabold">Your sets</h2>
        <form class="flex gap-2" @submit.prevent="onCreate">
          <input
            v-model="newName"
            class="min-w-0 flex-1 rounded-xl border border-cream/25 bg-ink px-3 py-2 text-cream"
            placeholder="New set name"
            maxlength="80"
          />
          <button type="submit" class="rounded-full bg-[#416f65] px-4 py-2 text-sm font-semibold text-white hover:bg-[#315b52] disabled:opacity-40" :disabled="busy">
            Create
          </button>
        </form>
        <p v-if="sets.length === 0" class="mt-4 text-sm text-taupe">
          {{ error ? 'The library did not load.' : 'No sets yet.' }}
        </p>
        <ul class="mt-4 space-y-2">
          <li v-for="set in sets" :key="set.id">
            <div
              class="rounded-xl border px-3 py-3"
              :class="set.id === selectedId ? 'border-[#6c9d8e] bg-[#e2eee6]' : 'border-cream/15'"
            >
              <button type="button" class="w-full text-left" @click="requestSelect(set.id)">
                <span class="block break-words font-serif text-xl font-bold">{{ set.name }}</span>
                <span class="text-sm text-taupe">{{ set.questions.length }} questions</span>
              </button>
              <div class="mt-2 flex gap-2">
                <button
                  type="button"
                  class="text-sm text-cream-dim underline decoration-cream/30"
                  :disabled="busy"
                  @click="onDuplicate(set.id)"
                >
                  Duplicate
                </button>
                <button
                  type="button"
                  class="text-sm text-coral underline decoration-coral/40"
                  :disabled="busy"
                  @click="onDelete(set.id, set.name)"
                >
                  Delete
                </button>
              </div>
            </div>
          </li>
        </ul>
      </section>

      <section v-if="selected" class="game-card p-5 sm:p-7">
        <label class="block">
          <span class="mb-2 block text-sm font-semibold text-cream">Set name</span>
          <input
            v-model="draftName"
            maxlength="80"
            class="w-full rounded-xl border border-cream/25 bg-ink px-3 py-3 font-serif text-2xl font-bold text-cream"
          />
        </label>
        <div class="mt-6">
          <QuestionEditor :questions="draftQuestions" @edit="draftQuestions = $event" />
        </div>
        <div class="mt-6 flex flex-wrap items-center gap-3">
          <button
            type="button"
            class="rounded-full bg-[#416f65] px-5 py-2.5 font-semibold text-white hover:bg-[#315b52] disabled:opacity-40"
            :disabled="busy || !dirty"
            @click="onSave"
          >
            Save set
          </button>
          <button
            type="button"
            class="rounded-full border border-cream/20 px-5 py-2.5 text-cream disabled:opacity-40"
            :disabled="busy"
            @click="onDuplicate(selected.id)"
          >
            Duplicate
          </button>
          <p v-if="dirty" class="text-sm text-gold">Unsaved changes</p>
        </div>
      </section>
      <section v-else class="rounded-2xl border border-dashed border-cream/30 p-6 text-cream-dim">
        Create a set to start editing poles.
      </section>
    </div>
  </main>
</template>
