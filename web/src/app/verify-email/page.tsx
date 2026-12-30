import type { Metadata } from 'next'
import { VerifyEmailForm } from './VerifyEmailForm'

export const metadata: Metadata = {
  title: 'Confirm your email address',
  robots: { index: false, follow: false },
  // The address holds the personal link, so it must not travel to other sites.
  referrer: 'no-referrer',
}

export default async function VerifyEmailPage({
  searchParams,
}: {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>
}) {
  const { token } = await searchParams
  return <VerifyEmailForm token={typeof token === 'string' ? token : ''} />
}
