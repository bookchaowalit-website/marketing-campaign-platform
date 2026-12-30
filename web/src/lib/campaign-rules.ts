// The rules for sending campaigns as the pages show them. The server checks all
// of them again: nothing here is what keeps a mail from going out.

type ChipColor = 'default' | 'success' | 'warning' | 'error' | 'info'

/** The server's own words for a refused request, or the fallback. */
export function serverMessage(error: unknown, fallback: string): string {
  const message = (error as { response?: { data?: { error?: unknown } } })?.response?.data?.error
  return typeof message === 'string' && message ? message : fallback
}

// --- consent ---------------------------------------------------------------

export const emptyConsent = { source: '', wording: '', time: '' }

export const consentComplete = (c: typeof emptyConsent) =>
  Boolean(c.source.trim() && c.wording.trim() && c.time) && new Date(c.time).getTime() <= Date.now()

/** The form holds local time, the server wants the exact moment. */
export const consentRequest = (c: typeof emptyConsent) => ({
  source: c.source.trim(),
  wording_version: c.wording.trim(),
  obtained_at: new Date(c.time).toISOString(),
})

export function consentLabel(s: { consent_state: string; status: string }): { label: string; color: ChipColor } {
  if (s.consent_state === 'withdrawn') return { label: s.status === 'complained' ? 'Reported spam' : 'Unsubscribed', color: 'default' }
  if (s.consent_state === 'granted') return s.status === 'active' ? { label: 'Agreed', color: 'success' } : { label: `Agreed, ${s.status}`, color: 'warning' }
  return { label: 'Not recorded', color: 'warning' }
}
