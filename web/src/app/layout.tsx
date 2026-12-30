import { Providers } from './providers'
import './globals.css'
import type { Metadata } from 'next'
import { inter, notoSansThai, preloadFonts } from './fonts'
import ErrorBoundary from '@/components/ErrorBoundary'
import EmotionRegistry from './emotion-registry'

export const metadata: Metadata = {
  title: 'MarketPro - Marketing Dashboard',
  description: 'Marketing SaaS Platform',
}

export default function RootLayout({
  children,
}: {
  children: React.ReactNode
}) {
  preloadFonts(inter, notoSansThai)
  return (
    <html lang="en" className={`${inter.variable} ${notoSansThai.variable}`}>
      <body>
        <a className="skip-link" href="#main-content">
          Skip to main content
        </a>
        <EmotionRegistry>
          <ErrorBoundary>
            <Providers>
              {children}
            </Providers>
          </ErrorBoundary>
        </EmotionRegistry>
      </body>
    </html>
  )
}
