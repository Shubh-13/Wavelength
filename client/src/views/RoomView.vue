<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { storeToRefs } from 'pinia'
import Dial from '@/components/Dial.vue'
import Leaderboard from '@/components/Leaderboard.vue'
import QuestionEditor from '@/components/QuestionEditor.vue'
import { useGameStore } from '@/stores/game'
import type { Phase, Pole } from '@/types'

const route = useRoute()
const game = useGameStore()
const { view, privateTarget, connected, connecting } = storeToRefs(game)

const draft = ref<Pole[]>([])
const dirty = ref(false)
const localError = ref<string | null>(null)
const copied = ref(false)
let copyTimer = 0

const codeParam = computed(() => {
  const value = route.params.code
  return typeof value === 'string' ? value : ''
})

const phaseLabel: Record<Phase, string> = {
  lobby: 'Lobby',
  clue: 'Clue',
  guessing: 'Guessing',
  reveal: 'Reveal',
  finished: 'Finished',
}

const clueDraft = ref('')
const now = ref(Date.now())
let clock = 0

onMounted(() => {
  clock = window.setInterval(() => {
    now.value = Date.now()
  }, 200)
})
onUnmounted(() => window.clearInterval(clock))

const clueSeconds = computed(() => {
  const deadline = view.value?.clueDeadline
  if (deadline == null) return null
  return Math.max(0, Math.ceil((deadline - now.value) / 1000))
})

const clueClock = computed(() => {
  const seconds = clueSeconds.value
  if (seconds == null) return null
  const minutes = Math.floor(seconds / 60)
  const rest = seconds % 60
  return `${minutes}:${rest.toString().padStart(2, '0')}`
})

function sendClue() {
  const text = clueDraft.value.trim()
  if (!text) {
    localError.value = 'Enter a clue.'
    return
  }
  localError.value = null
  game.submitClue(text)
}

function copyQuestions(questions: Pole[]) {
  return questions.map((question) => ({ left: question.left, right: question.right }))
}

watch(
  () => view.value?.questions,
  () => {
    const current = view.value
    if (!current || dirty.value) return
    draft.value = copyQuestions(current.questions)
  },
  { deep: true, immediate: true },
)

watch(
  () => view.value?.phase,
  (phase, previous) => {
    if (phase === 'clue') clueDraft.value = ''
    if (phase === 'lobby' && previous && previous !== 'lobby') {
      dirty.value = false
      localError.value = null
      const current = view.value
      if (current) draft.value = copyQuestions(current.questions)
    }
  },
)

const canDrag = computed(() => {
  const current = view.value
  if (!current) return false
  return current.phase === 'guessing' && !current.you.isPsychic && !current.you.locked && !current.paused
})

const activeAngle = computed(() => {
  const current = view.value
  if (!current || current.phase !== 'guessing' || current.you.isPsychic) return null
  return current.you.angle ?? 0.5
})

const wedgeTarget = computed(() => {
  const current = view.value
  if (!current) return null
  if ((current.phase === 'clue' || current.phase === 'guessing') && current.you.isPsychic) return privateTarget.value
  if (current.phase === 'reveal' || current.phase === 'finished') return current.target
  return null
})

const markers = computed(() => {
  const current = view.value
  if (!current?.needles) return []
  if (current.phase !== 'reveal' && current.phase !== 'finished') return []
  return current.needles.flatMap((needle) =>
    needle.angle == null
      ? []
      : [{ seatId: needle.seatId, angle: needle.angle, self: needle.seatId === current.you.seatId }],
  )
})

const roundRows = computed(() => {
  const current = view.value
  if (!current) return []
  const rows = current.needles
    ? current.needles.map((needle) => ({
        seatId: needle.seatId,
        name: needle.name,
        points: needle.points,
      }))
    : current.players.map((player) => ({
        seatId: player.seatId,
        name: player.name,
        points: player.roundPoints ?? 0,
      }))
  return [...rows].sort((a, b) => b.points - a.points || a.name.localeCompare(b.name))
})

const lockedNames = computed(() =>
  (view.value?.players ?? []).filter((player) => player.locked).map((player) => player.name),
)

const questionCount = computed(() => view.value?.questions.length ?? 0)

function onDraft(questions: Pole[]) {
  draft.value = questions
  dirty.value = true
  localError.value = null
}

function saveQuestions() {
  const current = view.value
  if (!current?.you.isAdmin) return
  const questions = draft.value.map((question) => ({
    left: question.left.trim(),
    right: question.right.trim(),
  }))
  if (questions.some((question) => question.left === '' || question.right === '')) {
    localError.value = 'Every question needs a left and a right pole.'
    return
  }
  localError.value = null
  dirty.value = false
  draft.value = questions
  game.updateRoomQuestions(questions)
}

function onRoundCount(event: Event) {
  const current = view.value
  const target = event.target
  if (!current || !(target instanceof HTMLInputElement)) return
  const max = current.questions.length
  const parsed = Number.parseInt(target.value, 10)
  if (!Number.isFinite(parsed) || max < 1) {
    target.value = String(current.roundCount)
    return
  }
  const count = Math.min(max, Math.max(1, parsed))
  target.value = String(count)
  if (count !== current.roundCount) game.setRoundCount(count)
}

function confirmEndGame() {
  const activeRound = view.value?.phase === 'clue' || view.value?.phase === 'guessing'
  const consequence = activeRound
    ? 'The current round will be discarded, and completed scores will be kept.'
    : 'Completed scores will be kept.'
  if (window.confirm(`End the game for everyone? ${consequence}`)) game.endGame()
}

async function copyCode() {
  const current = view.value
  if (!current) return
  try {
    await navigator.clipboard.writeText(current.code)
    copied.value = true
    window.clearTimeout(copyTimer)
    copyTimer = window.setTimeout(() => {
      copied.value = false
    }, 1600)
  } catch {
    localError.value = 'Could not copy the room code.'
  }
}

function onTrial(event: Event) {
  const target = event.target
  if (!(target instanceof HTMLInputElement)) return
  game.setTrial(target.checked)
}

function pointsClass(points: number) {
  if (points === 4) return 'text-[#1f7a45]'
  if (points === 3) return 'text-[#9a7420]'
  if (points === 2) return 'text-[#c23b32]'
  return 'text-taupe'
}
</script>

<template>
  <div class="flex flex-1 flex-col">
  <div v-if="view" class="grid flex-1 lg:grid-cols-[minmax(0,1fr)_20rem]">
    <section class="min-w-0 px-5 py-6 sm:px-8 lg:px-10">
      <header class="flex flex-wrap items-end justify-between gap-4 border-b border-cream/15 pb-5">
        <div>
          <RouterLink to="/" class="flex items-center gap-2 font-serif text-xl font-black tracking-tight text-cream"><span class="brand-mark">w</span> wavelength</RouterLink>
          <p class="eyebrow mt-5">Room code</p>
          <p class="mt-1 font-serif text-4xl font-black tracking-[0.18em] sm:text-5xl">{{ view.code }}</p>
        </div>
        <div class="text-right">
          <p class="inline-block rounded-full bg-[#dcebe1] px-3 py-1 text-xs font-bold tracking-wider text-[#416f65] uppercase">{{ phaseLabel[view.phase] }}</p>
          <p v-if="view.phase !== 'lobby' && view.trial && view.roundNumber === 1" class="mt-1 text-cream-dim">
            Trial round
          </p>
          <p v-else-if="view.phase !== 'lobby'" class="mt-1 text-cream-dim">
            Round {{ view.roundNumber }} of {{ view.roundCount }}
          </p>
          <button type="button" class="mt-2 block w-full text-right text-sm font-semibold text-[#416f65] underline decoration-[#8cb5a7]" @click="copyCode">
            {{ copied ? 'Copied!' : 'Copy code' }}
          </button>
          <button
            v-if="view.you.isAdmin && (view.phase === 'clue' || view.phase === 'guessing' || view.phase === 'reveal')"
            type="button"
            class="mt-2 block w-full text-right text-sm font-semibold text-coral underline decoration-coral/40"
            @click="confirmEndGame"
          >
            End game
          </button>
          <p v-if="!connected" class="mt-1 text-sm text-gold">Reconnecting…</p>
        </div>
      </header>

      <div
        v-if="view.phase === 'clue' && clueClock"
        class="mt-5 flex items-center justify-between gap-4 rounded-2xl border border-[#dfc47e] bg-[#faedc3] px-5 py-4"
      >
        <div>
          <p class="eyebrow">Clue clock</p>
          <p v-if="view.you.isPsychic" class="mt-1 text-cream-dim">Write your clue before this hits zero.</p>
          <p v-else class="mt-1 text-cream-dim">{{ view.psychicName || 'The Psychic' }} is writing a clue.</p>
        </div>
        <p class="font-serif text-4xl leading-none font-black tabular-nums text-gold sm:text-6xl">{{ clueClock }}</p>
      </div>

      <div v-if="view.phase === 'lobby'" class="mt-8 grid gap-8">
        <div>
          <p class="eyebrow">Gather around</p>
          <h1 class="mt-2 font-serif text-4xl font-black">In the room</h1>
          <p class="mt-2 text-cream-dim">Share the room code and let everyone settle in.</p>
        </div>

        <div v-if="view.you.isAdmin" class="game-card p-5 sm:p-7">
          <p class="eyebrow">Host controls</p>
          <h2 class="mt-1 font-serif text-3xl font-extrabold">Set up this game</h2>
          <p class="mt-2 max-w-xl text-cream-dim">
            Edits here are for this game only. The question library is left unchanged.
          </p>
          <label class="mt-4 block max-w-xs">
            <span class="mb-2 block text-sm font-semibold text-cream">Rounds</span>
            <input
              type="number"
              :min="1"
              :max="Math.max(questionCount, 1)"
              :value="view.roundCount"
              :disabled="questionCount < 1"
              class="w-full rounded-xl border border-cream/25 bg-ink px-3 py-2 text-cream"
              @change="onRoundCount"
            />
          </label>
          <label class="mt-5 flex max-w-xl items-start gap-3">
            <input
              type="checkbox"
              class="mt-1 h-4 w-4 accent-[#416f65]"
              :checked="view.trial"
              @change="onTrial"
            />
            <span>
              <span class="block font-semibold text-cream">Trial round</span>
              <span class="mt-1 block text-sm text-cream-dim">
                You are the Psychic for the first round and can explain the rules. That round is not scored.
              </span>
            </span>
          </label>
          <details class="mt-6">
            <summary class="cursor-pointer font-serif text-xl font-extrabold">
              Questions for this game
              <span class="ml-2 font-sans text-sm font-semibold text-cream-dim">{{ questionCount }}</span>
            </summary>
            <div class="mt-3">
              <QuestionEditor :questions="draft" @edit="onDraft" />
            </div>
          </details>
          <p v-if="localError" class="mt-3 text-coral">{{ localError }}</p>
          <div class="mt-5 flex flex-wrap gap-3">
            <button
              type="button"
              class="rounded-full border border-cream/20 px-5 py-2.5 text-cream disabled:opacity-40"
              :disabled="!dirty"
              @click="saveQuestions"
            >
              Save for this game
            </button>
            <button
              type="button"
              class="rounded-full bg-[#416f65] px-5 py-2.5 font-semibold text-white hover:bg-[#315b52] disabled:opacity-40"
              :disabled="dirty || questionCount < 1 || view.roundCount < 1 || view.roundCount > questionCount"
              @click="game.startGame()"
            >
              Start game
            </button>
          </div>
        </div>

        <div v-else class="game-card p-5 sm:p-7">
          <p class="eyebrow">Almost there</p>
          <h2 class="mt-1 font-serif text-3xl font-extrabold">Waiting for the host to start</h2>
          <p class="mt-2 text-cream-dim">{{ view.roundCount }} rounds queued.</p>
        </div>
      </div>

      <div v-else class="mt-6">
        <div class="mb-4 space-y-2">
          <p
            v-if="view.paused && (view.phase === 'guessing' || view.phase === 'clue')"
            class="rounded-xl border border-gold/40 bg-[#faedc3] px-4 py-3 font-serif text-xl font-bold text-gold"
          >
            Waiting for the Psychic to reconnect
          </p>
          <p v-if="view.phase === 'finished'" class="font-serif text-4xl font-black sm:text-5xl">The match is over!</p>
          <template v-if="view.phase === 'clue'">
            <p v-if="view.you.isPsychic" class="font-serif text-2xl font-extrabold text-cream sm:text-3xl">
              You are the Psychic. Type a clue and press Enter.
            </p>
            <div v-else>
              <p class="font-serif text-2xl font-extrabold sm:text-3xl">Psychic: {{ view.psychicName || '—' }}</p>
              <p class="mt-1 text-lg text-cream-dim">Writing a clue</p>
            </div>
            <form
              v-if="view.you.isPsychic && !view.paused"
              class="mx-auto mt-3 flex max-w-xl gap-2"
              @submit.prevent="sendClue"
            >
              <input
                v-model="clueDraft"
                maxlength="80"
                class="min-w-0 flex-1 rounded-xl border border-cream/25 bg-panel px-4 py-3 text-lg text-cream"
                placeholder="Your clue"
                autofocus
              />
              <button type="submit" class="rounded-full bg-[#416f65] px-5 py-2.5 font-semibold text-white hover:bg-[#315b52]">
                Enter
              </button>
            </form>
            <p v-if="localError && view.phase === 'clue'" class="text-coral">{{ localError }}</p>
          </template>
          <template v-if="!view.roundCancelled && (view.phase === 'guessing' || view.phase === 'reveal' || view.phase === 'finished')">
            <p v-if="view.phase === 'guessing' && view.you.isPsychic" class="font-serif text-2xl font-extrabold text-cream">
              You are the Psychic.
            </p>
            <p v-else-if="view.phase === 'guessing'" class="font-serif text-2xl font-extrabold">
              Psychic: {{ view.psychicName || '—' }}
            </p>
            <div v-if="view.clue" class="rounded-2xl border border-[#dfc47e] bg-[#faedc3] px-5 py-4">
              <p class="eyebrow">The clue</p>
              <p class="mt-1 break-words text-2xl font-semibold leading-snug text-cream sm:text-3xl">{{ view.clue }}</p>
            </div>
            <p v-else-if="view.phase === 'guessing'" class="text-lg text-cream-dim">No clue</p>
          </template>
        </div>

        <div v-if="!view.roundCancelled" :class="view.paused && (view.phase === 'guessing' || view.phase === 'clue') ? 'opacity-70' : ''">
          <Dial
            :left="view.question?.left ?? ''"
            :right="view.question?.right ?? ''"
            :target="wedgeTarget"
            :active-angle="activeAngle"
            :can-drag="canDrag"
            :markers="markers"
            :class="canDrag ? '' : 'pointer-events-none'"
            @move="game.setNeedle"
          />
        </div>

        <div v-if="view.phase === 'clue' || view.phase === 'guessing'" class="mx-auto mt-4 flex max-w-3xl flex-wrap items-center justify-center gap-3 text-center">
          <button
            v-if="view.phase === 'guessing' && !view.you.isPsychic"
            type="button"
            class="rounded-full bg-[#416f65] px-6 py-3 font-semibold text-white hover:bg-[#315b52] disabled:opacity-40"
            :disabled="!canDrag"
            @click="game.lockGuess()"
          >
            {{ view.you.locked ? 'Locked' : 'Lock in' }}
          </button>
          <button
            v-if="view.you.isAdmin"
            type="button"
            class="rounded-full border border-cream/25 px-5 py-2.5 text-cream"
            @click="game.endRound()"
          >
            End round
          </button>
          <p v-if="view.phase === 'guessing' && canDrag" class="text-cream-dim">Drag your needle, then lock it in.</p>
          <p v-else-if="view.phase === 'guessing' && view.you.locked" class="text-cream-dim">Your needle is locked.</p>
          <p v-if="view.phase === 'guessing' && lockedNames.length" class="w-full text-center text-sm text-taupe">
            Locked in: {{ lockedNames.join(', ') }}
          </p>
        </div>

        <div v-if="view.phase === 'finished' && view.roundCancelled" class="game-card mx-auto mt-6 max-w-xl p-5 sm:p-6">
          <p class="text-cream-dim">The host ended the game. This round was not scored; completed scores are shown on the leaderboard.</p>
          <button
            v-if="view.you.isAdmin"
            type="button"
            class="mt-5 rounded-full bg-[#416f65] px-5 py-2.5 font-semibold text-white hover:bg-[#315b52]"
            @click="game.returnToLobby()"
          >
            Back to lobby
          </button>
        </div>

        <div v-if="!view.roundCancelled && (view.phase === 'reveal' || view.phase === 'finished')" class="game-card mx-auto mt-6 max-w-xl p-5 sm:p-6">
          <p class="eyebrow">The results are in</p>
          <h2 class="mt-1 font-serif text-3xl font-extrabold">This round</h2>
          <p v-if="view.trial && view.roundNumber === 1" class="mt-2 text-cream-dim">
            Trial round. These points are not added to the score.
          </p>
          <ul class="mt-3 divide-y divide-cream/10">
            <li
              v-for="row in roundRows"
              :key="row.seatId"
              class="flex items-baseline justify-between gap-4 py-2"
            >
              <span class="truncate text-lg font-semibold">{{ row.name }}</span>
              <span class="font-serif text-xl font-extrabold tabular-nums" :class="pointsClass(row.points)">{{ row.points }} <span class="text-sm">pts</span></span>
            </li>
          </ul>
          <div class="mt-5">
            <button
              v-if="view.phase === 'reveal' && view.you.isAdmin"
              type="button"
              class="rounded-full bg-[#416f65] px-5 py-2.5 font-semibold text-white hover:bg-[#315b52]"
              @click="game.nextRound()"
            >
              Next round
            </button>
            <button
              v-if="view.phase === 'finished' && view.you.isAdmin"
              type="button"
              class="rounded-full bg-[#416f65] px-5 py-2.5 font-semibold text-white hover:bg-[#315b52]"
              @click="game.returnToLobby()"
            >
              Back to lobby
            </button>
          </div>
        </div>
      </div>
    </section>

    <Leaderboard :players="view.players" :you-id="view.you.seatId" :phase="view.phase" />
  </div>

  <main v-else class="flex flex-1 flex-col items-center justify-center px-6 text-center">
    <p class="font-serif text-5xl font-black tracking-[0.2em]">{{ codeParam }}</p>
    <p v-if="connecting" class="mt-4 text-lg text-cream-dim">Connecting…</p>
    <template v-else>
      <p class="mt-4 max-w-md text-lg text-cream-dim">
        Join from the home screen so the room knows your name.
      </p>
      <RouterLink
        :to="{ name: 'home', query: codeParam ? { code: codeParam } : {} }"
        class="mt-6 rounded-full bg-[#416f65] px-5 py-2.5 font-semibold text-white hover:bg-[#315b52]"
      >
        Go to home
      </RouterLink>
    </template>
  </main>
  </div>
</template>
