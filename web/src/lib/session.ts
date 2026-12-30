/** Whether a signed session ends within the next minutes, or cannot be read. */
export function expiresSoon(signed: string, minutes = 5, now = Date.now()): boolean {
  try {
    const claims = JSON.parse(atob(signed.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')))
    return typeof claims.exp !== 'number' || claims.exp * 1000 - now < minutes * 60_000
  } catch {
    return true
  }
}

/** The server refused the session itself. A limit, an outage or a lost connection says nothing about it. */
export function sessionRefused(error: unknown): boolean {
  const status = (error as { response?: { status?: number } } | null)?.response?.status
  return status === 400 || status === 401 || status === 403
}
