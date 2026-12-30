'use client'

import { useMutation, useQuery } from '@tanstack/react-query'
import { Alert, Box, Button, CircularProgress, Paper, Typography } from '@mui/material'
import UnsubscribeIcon from '@mui/icons-material/Unsubscribe'
import { LinkNotValidError, checkUnsubscribe, unsubscribe } from '@/lib/unsubscribe-api'

export function UnsubscribeForm({ token }: { token: string }) {
  // Looking changes nothing: only the button below unsubscribes.
  const state = useQuery({
    queryKey: ['unsubscribe', token],
    queryFn: () => checkUnsubscribe(token),
    retry: (count, error) => !(error instanceof LinkNotValidError) && count < 2,
    refetchOnWindowFocus: false,
  })
  const leave = useMutation({ mutationFn: () => unsubscribe(token) })
  const done = leave.isSuccess || state.data?.unsubscribed

  return (
    <Box
      component="main"
      id="main-content"
      sx={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', bgcolor: 'background.default', p: 2 }}
    >
      <Paper elevation={3} sx={{ p: { xs: 3, sm: 4 }, maxWidth: 420, width: '100%', display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Box sx={{ display: 'flex', justifyContent: 'center' }}>
          <UnsubscribeIcon sx={{ fontSize: 48, color: 'primary.main' }} />
        </Box>
        <Typography variant="h5" component="h1" fontWeight="bold" textAlign="center">
          Unsubscribe
        </Typography>

        {state.isPending ? (
          <Box role="status" aria-label="Checking the link" sx={{ display: 'flex', justifyContent: 'center', py: 2 }}>
            <CircularProgress />
          </Box>
        ) : done ? (
          <Alert severity="success">You are unsubscribed. We will not send you marketing mail again.</Alert>
        ) : state.error instanceof LinkNotValidError ? (
          <Alert severity="error">
            This unsubscribe link is not valid. Open the link in the mail again, and check that the whole address was copied.
          </Alert>
        ) : state.isError ? (
          <>
            <Alert severity="error">The link could not be checked. Nothing was changed.</Alert>
            <Button variant="outlined" size="large" onClick={() => state.refetch()} disabled={state.isFetching}>
              Try again
            </Button>
          </>
        ) : (
          <>
            <Typography color="text.secondary" textAlign="center">
              Do you want to stop getting marketing mail from us at the address this mail was sent to?
            </Typography>
            {leave.isError && <Alert severity="error">Unsubscribing did not work. Please try again.</Alert>}
            <Button variant="contained" size="large" onClick={() => leave.mutate()} disabled={leave.isPending}>
              {leave.isPending ? 'Unsubscribing...' : 'Unsubscribe'}
            </Button>
          </>
        )}
      </Paper>
    </Box>
  )
}
