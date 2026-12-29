import { preload } from 'react-dom'
import './fonts.css'

// The font files are in public/fonts, their CSS in fonts.css. The classes set the --font-* variables.
// next/font self-hosts both faces at build time (no runtime CDN). The variables go on <html>, not
// <body>: app-theme.css reads them from :root.
export const inter = {
  variable: 'ff-inter',
  preload: ['/fonts/inter-latin.b7d69baf.woff2'],
}

export const notoSansThai = {
  variable: 'ff-noto-sans-thai',
  preload: [
    '/fonts/noto-sans-thai-latin.65739977.woff2',
    '/fonts/noto-sans-thai-thai.0558c764.woff2',
  ],
}

/** Asks for the main files before the CSS is read. Call it in the layout with the fonts the page uses. */
export function preloadFonts(...fonts: { readonly preload: readonly string[] }[]) {
  for (const href of fonts.flatMap((font) => font.preload)) {
    preload(href, { as: 'font', type: 'font/woff2', crossOrigin: 'anonymous' })
  }
}
