<script setup lang="ts">
import type { Pole } from '@/types'

const props = defineProps<{
  questions: Pole[]
  readonly?: boolean
}>()

const emit = defineEmits<{
  edit: [questions: Pole[]]
}>()

function replace(next: Pole[]) {
  emit('edit', next)
}

function update(index: number, field: 'left' | 'right', value: string) {
  replace(props.questions.map((question, i) => (i === index ? { ...question, [field]: value } : question)))
}

function move(index: number, direction: -1 | 1) {
  const target = index + direction
  const current = props.questions[index]
  const swap = props.questions[target]
  if (!current || !swap) return
  const next = props.questions.slice()
  next[index] = swap
  next[target] = current
  replace(next)
}

function remove(index: number) {
  replace(props.questions.filter((_, i) => i !== index))
}

function add() {
  replace([...props.questions, { left: '', right: '' }])
}
</script>

<template>
  <div class="space-y-3">
    <p v-if="questions.length === 0" class="text-taupe">No questions yet.</p>
    <ol class="space-y-2">
      <li
        v-for="(question, index) in questions"
        :key="index"
        class="grid grid-cols-1 items-center gap-3 rounded-xl border border-cream/15 bg-ink/60 p-4 sm:grid-cols-[auto_minmax(0,1fr)_minmax(0,1fr)]"
      >
        <span class="flex h-8 w-8 items-center justify-center rounded-full bg-[#dcebe1] font-serif text-sm font-extrabold text-[#416f65] tabular-nums">{{ index + 1 }}</span>
        <template v-if="readonly">
          <p class="font-serif text-xl text-cream">{{ question.left || '—' }}</p>
          <p class="font-serif text-xl text-cream sm:text-right">{{ question.right || '—' }}</p>
        </template>
        <template v-else>
          <label class="block">
            <span class="mb-1 block text-xs font-semibold tracking-wide text-cream-dim uppercase">Left</span>
            <input
              :value="question.left"
              class="w-full rounded-lg border border-cream/25 bg-panel px-3 py-2 text-cream"
              @input="update(index, 'left', ($event.target as HTMLInputElement).value)"
            />
          </label>
          <label class="block">
            <span class="mb-1 block text-xs font-semibold tracking-wide text-cream-dim uppercase">Right</span>
            <input
              :value="question.right"
              class="w-full rounded-lg border border-cream/25 bg-panel px-3 py-2 text-cream"
              @input="update(index, 'right', ($event.target as HTMLInputElement).value)"
            />
          </label>
          <div class="flex flex-wrap gap-2 sm:col-start-2 sm:col-end-4">
            <button
              type="button"
              class="rounded-lg border border-cream/20 bg-panel px-3 py-1.5 text-sm text-cream disabled:opacity-40"
              :disabled="index === 0"
              :aria-label="`Move question ${index + 1} up`"
              @click="move(index, -1)"
            >
              Up
            </button>
            <button
              type="button"
              class="rounded-lg border border-cream/20 bg-panel px-3 py-1.5 text-sm text-cream disabled:opacity-40"
              :disabled="index === questions.length - 1"
              :aria-label="`Move question ${index + 1} down`"
              @click="move(index, 1)"
            >
              Down
            </button>
            <button
              type="button"
              class="rounded-lg border border-coral/40 bg-panel px-3 py-1.5 text-sm text-coral"
              :aria-label="`Delete question ${index + 1}`"
              @click="remove(index)"
            >
              Delete
            </button>
          </div>
        </template>
      </li>
    </ol>
    <button
      v-if="!readonly"
      type="button"
      class="rounded-full border border-[#689589] bg-[#e2eee6] px-4 py-2 text-sm font-semibold text-cream hover:bg-[#cde2d5]"
      @click="add"
    >
      + Add question
    </button>
  </div>
</template>
