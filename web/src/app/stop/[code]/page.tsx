import type { Metadata } from 'next'
import { UnsubscribeForm } from '../../unsubscribe/UnsubscribeForm'

export const metadata: Metadata = {
  title: 'Stop messages',
  robots: { index: false, follow: false },
  // The address holds the personal link, so it must not travel to other sites.
  referrer: 'no-referrer',
}

/** The link at the end of every SMS. */
export default async function StopPage({ params }: { params: Promise<{ code: string }> }) {
  const { code } = await params
  return <UnsubscribeForm kind="sms" token={code} />
}
