// The unsubscribe link of a mail. The visitor has no account, so this does not
// use the client that adds a login and sends people to the login page.

export class LinkNotValidError extends Error {}

async function call(method: 'GET' | 'POST', token: string): Promise<{ unsubscribed: boolean }> {
  const response = await fetch(`/api/go/v1/email/unsubscribe?token=${encodeURIComponent(token)}`, {
    method,
    headers: { Accept: 'application/json' },
    cache: 'no-store',
  })
  if (response.status === 400) throw new LinkNotValidError('This unsubscribe link is not valid')
  if (!response.ok) throw new Error(`The server answered ${response.status}`)
  return response.json()
}

export const checkUnsubscribe = (token: string) => call('GET', token)
export const unsubscribe = (token: string) => call('POST', token)
