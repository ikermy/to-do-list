export interface AuthUser {
  id: string
  telegramId: number
  username?: string
  firstName?: string
  lastName?: string
  photoUrl?: string
}

export interface MeResponse {
  authEnabled: boolean
  authenticated: boolean
  telegramBotUsername?: string
  user?: AuthUser
}

/** Fetches the current authentication state. */
export async function fetchMe(): Promise<MeResponse> {
  const response = await fetch('/api/v1/auth/me', {
    credentials: 'same-origin',
    headers: { Accept: 'application/json' },
  })
  if (!response.ok) {
    throw new Error(`auth/me failed: ${response.status}`)
  }
  return (await response.json()) as MeResponse
}

/** Ends the current session. */
export async function logout(): Promise<void> {
  const response = await fetch('/api/v1/auth/logout', {
    method: 'POST',
    credentials: 'same-origin',
  })
  if (!response.ok && response.status !== 401) {
    throw new Error(`logout failed: ${response.status}`)
  }
}
