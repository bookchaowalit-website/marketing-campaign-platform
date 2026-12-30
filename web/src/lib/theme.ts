import { createTheme, ThemeOptions } from '@mui/material/styles'

const lightThemeOptions: ThemeOptions = {
  palette: {
    mode: 'light',
    primary: {
      main: '#2563eb',
      light: '#60a5fa',
      dark: '#1d4ed8',
    },
    secondary: {
      main: '#7c3aed',
      light: '#a78bfa',
      dark: '#6d28d9',
    },
    success: {
      main: '#10b981',
      light: '#34d399',
      dark: '#059669',
    },
    warning: {
      main: '#f59e0b',
      light: '#fbbf24',
      dark: '#d97706',
    },
    error: {
      main: '#ef4444',
      light: '#f87171',
      dark: '#dc2626',
    },
    background: {
      default: '#f5f5f5',
      paper: '#ffffff',
    },
  },
  typography: {
    // Latin first (Inter, next/font on <html>), then Noto Sans Thai for Thai text (design floor).
    fontFamily: 'var(--font-inter), var(--font-noto-sans-thai), "Helvetica", "Arial", sans-serif',
    // Thai line-height floor: body >= 1.6 (allVariants applies to every variant, headings below).
    allVariants: { lineHeight: 1.6 },
    h1: {
      fontSize: '2.5rem',
      lineHeight: 1.35,
      fontWeight: 700,
    },
    h2: {
      fontSize: '2rem',
      lineHeight: 1.35,
      fontWeight: 700,
    },
    h3: {
      fontSize: '1.5rem',
      lineHeight: 1.35,
      fontWeight: 600,
    },
    h4: {
      fontSize: '1.25rem',
      lineHeight: 1.35,
      fontWeight: 600,
    },
    h5: {
      fontSize: '1rem',
      lineHeight: 1.35,
      fontWeight: 600,
    },
    h6: {
      fontSize: '0.875rem',
      lineHeight: 1.35,
      fontWeight: 600,
    },
  },
  shape: {
    borderRadius: 8,
  },
  components: {
    MuiButton: {
      styleOverrides: {
        root: {
          textTransform: 'none',
          borderRadius: 8,
          fontWeight: 500,
        },
      },
    },
    MuiCard: {
      styleOverrides: {
        root: {
          borderRadius: 12,
          boxShadow: '0 4px 6px -1px rgba(0, 0, 0, 0.1)',
        },
      },
    },
    MuiPaper: {
      styleOverrides: {
        root: {
          borderRadius: 8,
        },
      },
    },
    MuiTableContainer: {
      // An empty table's message is measured against the part of the table that shows.
      styleOverrides: { root: { '&:has(.empty-state)': { containerType: 'inline-size' } } },
    },
    MuiDrawer: {
      styleOverrides: {
        paper: {
          borderRight: 'none',
        },
      },
    },
  },
}

const darkThemeOptions: ThemeOptions = {
  palette: {
    mode: 'dark',
    primary: {
      main: '#60a5fa',
      light: '#93c5fd',
      dark: '#3b82f6',
    },
    secondary: {
      main: '#a78bfa',
      light: '#c4b5fd',
      dark: '#7c3aed',
    },
    success: {
      main: '#34d399',
      light: '#6ee7b7',
      dark: '#10b981',
    },
    warning: {
      main: '#fbbf24',
      light: '#fcd34d',
      dark: '#f59e0b',
    },
    error: {
      main: '#f87171',
      light: '#fca5a5',
      dark: '#ef4444',
    },
    background: {
      default: '#0f172a',
      paper: '#1e293b',
    },
  },
  typography: {
    // Latin first (Inter, next/font on <html>), then Noto Sans Thai for Thai text (design floor).
    fontFamily: 'var(--font-inter), var(--font-noto-sans-thai), "Helvetica", "Arial", sans-serif',
    // Thai line-height floor: body >= 1.6 (allVariants applies to every variant, headings below).
    allVariants: { lineHeight: 1.6 },
    h1: {
      fontSize: '2.5rem',
      lineHeight: 1.35,
      fontWeight: 700,
    },
    h2: {
      fontSize: '2rem',
      lineHeight: 1.35,
      fontWeight: 700,
    },
    h3: {
      fontSize: '1.5rem',
      lineHeight: 1.35,
      fontWeight: 600,
    },
    h4: {
      fontSize: '1.25rem',
      lineHeight: 1.35,
      fontWeight: 600,
    },
    h5: {
      fontSize: '1rem',
      lineHeight: 1.35,
      fontWeight: 600,
    },
    h6: {
      fontSize: '0.875rem',
      lineHeight: 1.35,
      fontWeight: 600,
    },
  },
  shape: {
    borderRadius: 8,
  },
  components: {
    MuiButton: {
      styleOverrides: {
        root: {
          textTransform: 'none',
          borderRadius: 8,
          fontWeight: 500,
        },
      },
    },
    MuiCard: {
      styleOverrides: {
        root: {
          borderRadius: 12,
          boxShadow: '0 4px 6px -1px rgba(0, 0, 0, 0.3)',
          backgroundColor: '#1e293b',
        },
      },
    },
    MuiPaper: {
      styleOverrides: {
        root: {
          borderRadius: 8,
          backgroundColor: '#1e293b',
        },
      },
    },
    MuiTableContainer: {
      // An empty table's message is measured against the part of the table that shows.
      styleOverrides: { root: { '&:has(.empty-state)': { containerType: 'inline-size' } } },
    },
    MuiDrawer: {
      styleOverrides: {
        paper: {
          borderRight: 'none',
          backgroundColor: '#0f172a',
        },
      },
    },
    MuiTableCell: {
      styleOverrides: {
        root: {
          borderBottom: '1px solid #334155',
        },
      },
    },
  },
}

export const lightTheme = createTheme(lightThemeOptions)
export const darkTheme = createTheme(darkThemeOptions)

export const theme = lightTheme // Default theme
