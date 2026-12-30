// The unsubscribe link of a mail or an SMS. The visitor has no account, so this does not
// use the client that adds a login and sends people to the login page.

export class LinkNotValidError extends Error {}

async function call(method: 'GET' | 'POST', address: string): Promise<{ unsubscribed: boolean }> {
  const response = await fetch(address, {
    method,
    headers: { Accept: 'application/json' },
    cache: 'no-store',
  })
  if (response.status === 400) throw new LinkNotValidError('This unsubscribe link is not valid')
  if (!response.ok) throw new Error(`The server answered ${response.status}`)
  return response.json()
}

const mail = (token: string) => `/api/go/v1/email/unsubscribe?token=${encodeURIComponent(token)}`
const sms = (code: string) => `/api/go/v1/sms/stop?code=${encodeURIComponent(code)}`

export const checkUnsubscribe = (token: string) => call('GET', mail(token))
export const unsubscribe = (token: string) => call('POST', mail(token))
export const checkStop = (code: string) => call('GET', sms(code))
export const stopSMS = (code: string) => call('POST', sms(code))
