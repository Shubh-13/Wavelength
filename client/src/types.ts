export interface Pole {
  left: string
  right: string
}

export interface StoredQuestion extends Pole {
  id: string
}

export interface QuestionSet {
  id: string
  name: string
  questions: StoredQuestion[]
}

export type Phase = 'lobby' | 'clue' | 'guessing' | 'reveal' | 'finished'

export interface You {
  seatId: string
  name: string
  isAdmin: boolean
  isPsychic: boolean
  total: number
  locked: boolean
  angle: number | null
  roundPoints: number | null
}

export interface Player {
  seatId: string
  name: string
  isAdmin: boolean
  connected: boolean
  total: number
  locked: boolean
  roundPoints: number | null
}

export interface Needle {
  seatId: string
  name: string
  angle: number | null
  points: number
  locked: boolean
}

export interface View {
  code: string
  phase: Phase
  paused: boolean
  you: You
  players: Player[]
  psychicSeatId: string | null
  psychicName: string | null
  question: Pole | null
  questionIndex: number
  roundCount: number
  roundNumber: number
  roundCancelled: boolean
  trial: boolean
  questions: Pole[]
  target: number | null
  needles: Needle[] | null
  clue: string | null
  clueDeadline: number | null
}

export interface StateMessage {
  type: 'state'
  view: View
  private: { target: number } | null
}

export interface ErrorMessage {
  type: 'error'
  message: string
}

export type ServerMessage = StateMessage | ErrorMessage

export type ClientCommand =
  | { type: 'create_room'; name: string; setId: string }
  | { type: 'join_room'; code: string; name: string }
  | { type: 'rejoin'; code: string; seatId: string }
  | { type: 'set_round_count'; count: number }
  | { type: 'set_trial'; trial: boolean }
  | { type: 'update_room_questions'; questions: Pole[] }
  | { type: 'start_game' }
  | { type: 'submit_clue'; text: string }
  | { type: 'set_needle'; angle: number }
  | { type: 'lock_guess' }
  | { type: 'end_round' }
  | { type: 'end_game' }
  | { type: 'next_round' }
  | { type: 'return_to_lobby' }
