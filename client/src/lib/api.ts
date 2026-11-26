import type { Pole, QuestionSet } from '@/types'

export class ApiError extends Error {
  status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers)
  headers.set('Accept', 'application/json')
  if (init?.body != null && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  const res = await fetch(path, { ...init, headers })
  if (res.status === 204) return undefined as T

  const text = await res.text()
  let data: unknown = null
  if (text) {
    try {
      data = JSON.parse(text) as unknown
    } catch {
      data = null
    }
  }

  if (!res.ok) {
    const message =
      data &&
      typeof data === 'object' &&
      'error' in data &&
      typeof (data as { error: unknown }).error === 'string'
        ? (data as { error: string }).error
        : `Request failed (${res.status})`
    throw new ApiError(message, res.status)
  }

  return data as T
}

export function listSets() {
  return request<{ sets: QuestionSet[] }>('/api/sets')
}

export function createSet(body: { name: string; questions: Pole[] }) {
  return request<QuestionSet>('/api/sets', {
    method: 'POST',
    body: JSON.stringify(body),
  })
}

export function updateSet(id: string, body: { name: string; questions: Pole[] }) {
  return request<QuestionSet>(`/api/sets/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(body),
  })
}

export function duplicateSet(id: string) {
  return request<QuestionSet>(`/api/sets/${encodeURIComponent(id)}/duplicate`, {
    method: 'POST',
  })
}

export function deleteSet(id: string) {
  return request<void>(`/api/sets/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  })
}
