import { Alert } from '@mui/material'

interface LoadErrorProps {
  what: string
}

// Shown when a request to the server failed. Never stand in for the data.
export function LoadError({ what }: LoadErrorProps) {
  return (
    <Alert severity="error" sx={{ mb: 2 }}>
      Could not load {what}. Check the connection and try again.
    </Alert>
  )
}
