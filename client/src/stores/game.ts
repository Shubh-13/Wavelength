import { ref } from 'vue'
import { defineStore } from 'pinia'
import type { Router } from 'vue-router'
import { createSocket } from '@/lib/socket'
import { clearSession, loadSession, saveSession } from '@/lib/session'
import type { ClientCommand, Pole, View } from '@/types'

let router: Router | null = null

export function bindRouter(instance: Router) {
  router = instance
}

type EnterMode = 'none' | 'rejoin' | 'create-join'

export const useGameStore = defineStore('game', () => {
  const view = ref<View | null>(null)
  const privateTarget = ref<number | null>(null)
  const error = ref<string | null>(null)
  const connected = ref(false)
  const connecting = ref(false)
  const pending = ref(false)

  let enterMode: EnterMode = 'none'
  let awaitingRejoin = false
  let lastNeedle: number | null = null

  const socket = createSocket({
    onStatus(open) {
      connected.value = open
      if (!open && enterMode !== 'none') connecting.value = true
    },
    onRejoin() {
      if (enterMode !== 'create-join') awaitingRejoin = true
    },
    onMessage(message) {
      pending.value = false
      connecting.value = false
      if (message.type === 'error') {
        error.value = message.message
        lastNeedle = null
        if (awaitingRejoin && view.value == null) {
          clearSession()
          awaitingRejoin = false
          enterMode = 'none'
          socket.stop()
        } else if (enterMode === 'create-join') {
          enterMode = 'none'
        }
        return
      }

      const next = message.view
      if (view.value?.phase !== next.phase || view.value?.roundNumber !== next.roundNumber) {
        lastNeedle = null
      }
      view.value = next
      privateTarget.value = message.private?.target ?? null
      saveSession(next.you.seatId, next.code)
      const shouldEnter = enterMode !== 'none'
      enterMode = 'none'
      awaitingRejoin = false
      error.value = null
      routeToRoom(next.code, shouldEnter)
    },
  })

  function routeToRoom(code: string, force: boolean) {
    if (!router) return
    const route = router.currentRoute.value
    if (route.name === 'room' && route.params.code === code) return
    if (!force && route.name !== 'room') return
    void router.replace({ name: 'room', params: { code } })
  }

  function send(command: ClientCommand) {
    socket.send(command)
  }

  function boot() {
    if (!loadSession() || !router) return
    const name = router.currentRoute.value.name
    if (name === 'home' || name === 'room') enterMode = 'rejoin'
    connecting.value = true
    socket.connect()
  }

  function createRoom(name: string, setId: string) {
    error.value = null
    pending.value = true
    awaitingRejoin = false
    enterMode = 'create-join'
    send({ type: 'create_room', name, setId })
  }

  function joinRoom(code: string, name: string) {
    error.value = null
    pending.value = true
    awaitingRejoin = false
    enterMode = 'create-join'
    send({ type: 'join_room', code, name })
  }

  function setRoundCount(count: number) {
    send({ type: 'set_round_count', count })
  }

  function setTrial(trial: boolean) {
    send({ type: 'set_trial', trial })
  }

  function updateRoomQuestions(questions: Pole[]) {
    send({ type: 'update_room_questions', questions })
  }

  function startGame() {
    send({ type: 'start_game' })
  }

  function submitClue(text: string) {
    send({ type: 'submit_clue', text })
  }

  function setNeedle(angle: number) {
    const current = view.value
    if (!current) return
    if (current.phase !== 'guessing' || current.you.isPsychic || current.you.locked || current.paused) {
      return
    }
    const clamped = Math.min(1, Math.max(0, angle))
    const quantized = Math.round(clamped * 10000) / 10000
    if (lastNeedle === quantized) return
    lastNeedle = quantized
    view.value = { ...current, you: { ...current.you, angle: quantized } }
    send({ type: 'set_needle', angle: quantized })
  }

  function lockGuess() {
    const current = view.value
    if (!current) return
    if (current.phase !== 'guessing' || current.you.isPsychic || current.you.locked || current.paused) {
      return
    }
    if (current.you.angle == null) setNeedle(0.5)
    send({ type: 'lock_guess' })
  }

  function endRound() {
    send({ type: 'end_round' })
  }

  function endGame() {
    send({ type: 'end_game' })
  }

  function nextRound() {
    send({ type: 'next_round' })
  }

  function returnToLobby() {
    send({ type: 'return_to_lobby' })
  }

  function dismissError() {
    error.value = null
  }

  return {
    view,
    privateTarget,
    error,
    connected,
    connecting,
    pending,
    boot,
    createRoom,
    joinRoom,
    setRoundCount,
    setTrial,
    updateRoomQuestions,
    startGame,
    submitClue,
    setNeedle,
    lockGuess,
    endRound,
    endGame,
    nextRound,
    returnToLobby,
    dismissError,
  }
})
