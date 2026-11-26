import { loadSession } from '@/lib/session'
import type { ClientCommand, ServerMessage, View } from '@/types'

export interface SocketHandlers {
  onMessage: (message: ServerMessage) => void
  onStatus: (open: boolean) => void
  onRejoin: () => void
}

function socketUrl() {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
  return `${proto}//${location.host}/ws`
}

function parseMessage(raw: unknown): ServerMessage | null {
  if (!raw || typeof raw !== 'object') return null
  const record = raw as Record<string, unknown>
  if (record.type === 'error' && typeof record.message === 'string') {
    return { type: 'error', message: record.message }
  }
  if (record.type === 'state' && record.view && typeof record.view === 'object') {
    let hidden: { target: number } | null = null
    const priv = record.private
    if (priv && typeof priv === 'object' && typeof (priv as { target: unknown }).target === 'number') {
      hidden = { target: (priv as { target: number }).target }
    }
    return {
      type: 'state',
      view: record.view as View,
      private: hidden,
    }
  }
  return null
}

export function createSocket(handlers: SocketHandlers) {
  let socket: WebSocket | null = null
  let want = false
  let attempt = 0
  let generation = 0
  let timer: ReturnType<typeof setTimeout> | null = null
  let queue: ClientCommand[] = []

  function clearTimer() {
    if (timer != null) {
      clearTimeout(timer)
      timer = null
    }
  }

  function schedule() {
    if (!want || timer != null) return
    const delay = Math.min(400 * 2 ** attempt, 4000)
    attempt += 1
    timer = setTimeout(() => {
      timer = null
      if (want) open()
    }, delay)
  }

  function open() {
    if (!want) return
    const gen = ++generation
    const next = new WebSocket(socketUrl())
    socket = next

    next.onopen = () => {
      if (gen !== generation) return
      attempt = 0
      handlers.onStatus(true)
      const pending = queue.splice(0)
      const enter = pending.filter((command) => command.type === 'create_room' || command.type === 'join_room')
      if (enter.length > 0) {
        const command = enter[enter.length - 1]
        if (command) next.send(JSON.stringify(command))
        return
      }
      const session = loadSession()
      if (session) {
        next.send(JSON.stringify({ type: 'rejoin', code: session.code, seatId: session.seatId }))
        handlers.onRejoin()
      }
      for (const command of pending) next.send(JSON.stringify(command))
    }

    next.onmessage = (event) => {
      if (gen !== generation) return
      let parsed: unknown
      try {
        parsed = JSON.parse(String(event.data)) as unknown
      } catch {
        handlers.onMessage({ type: 'error', message: 'The server sent a message that was not JSON.' })
        return
      }
      const message = parseMessage(parsed)
      if (!message) {
        handlers.onMessage({ type: 'error', message: 'The server sent a message the client does not understand.' })
        return
      }
      handlers.onMessage(message)
    }

    next.onerror = () => {
      next.close()
    }

    next.onclose = () => {
      if (gen !== generation) return
      socket = null
      handlers.onStatus(false)
      if (want) schedule()
    }
  }

  function connect() {
    want = true
    if (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)) {
      return
    }
    clearTimer()
    open()
  }

  function send(command: ClientCommand) {
    connect()
    if (socket && socket.readyState === WebSocket.OPEN) {
      socket.send(JSON.stringify(command))
      return
    }
    if (command.type === 'set_needle') {
      const index = queue.findIndex((item) => item.type === 'set_needle')
      if (index >= 0) queue[index] = command
      else queue.push(command)
      return
    }
    queue.push(command)
  }

  function stop() {
    want = false
    generation += 1
    clearTimer()
    queue = []
    socket?.close()
    socket = null
    handlers.onStatus(false)
  }

  return { connect, send, stop }
}
