const SEAT_KEY = 'wavelength.seatId'
const CODE_KEY = 'wavelength.code'
const NAME_KEY = 'wavelength.displayName'

export interface SeatSession {
  seatId: string
  code: string
}

export function loadSession(): SeatSession | null {
  const seatId = sessionStorage.getItem(SEAT_KEY)
  const code = sessionStorage.getItem(CODE_KEY)
  if (!seatId || !code) return null
  return { seatId, code }
}

export function saveSession(seatId: string, code: string) {
  sessionStorage.setItem(SEAT_KEY, seatId)
  sessionStorage.setItem(CODE_KEY, code)
}

export function clearSession() {
  sessionStorage.removeItem(SEAT_KEY)
  sessionStorage.removeItem(CODE_KEY)
}

export function loadDisplayName(): string {
  return localStorage.getItem(NAME_KEY) ?? ''
}

export function saveDisplayName(name: string) {
  localStorage.setItem(NAME_KEY, name)
}
