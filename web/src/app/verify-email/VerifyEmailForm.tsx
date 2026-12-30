'use client'

import { useMutation } from '@tanstack/react-query'
import { Alert, Box, Button, Paper, Typography } from '@mui/material'
import MarkEmailReadIcon from '@mui/icons-material/MarkEmailRead'
import Link from 'next/link'
import { authApi } from '@/lib/api-client'
import { serverMessage } from '@/lib/campaign-rules'

export function VerifyEmailForm({ token }: { token: string }) {
  // Opening the page changes nothing: a mail scanner that follows the link does not use it up.
  const confirm = useMutation({ mutationFn: () => authApi.verifyEmail(token) })

  return (
    <Box
      component="main"
      id="main-content"
      sx={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', bgcolor: 'background.default', p: 2 }}
    >
      <Paper elevation={3} sx={{ p: { xs: 3, sm: 4 }, maxWidth: 420, width: '100%', display: 'flex', flexDirection: 'column', gap: 2 }}>
        <Box sx={{ display: 'flex', justifyContent: 'center' }}>
          <MarkEmailReadIcon sx={{ fontSize: 48, color: 'primary.main' }} />
        </Box>
        <Typography variant="h5" component="h1" fontWeight="bold" textAlign="center">
          Confirm your email address
        </Typography>

        {confirm.isSuccess ? (
          <>
            <Alert severity="success">Your email address is confirmed.</Alert>
            <Button component={Link} href="/login" variant="contained" size="large">
              Go to sign in
            </Button>
          </>
        ) : !token ? (
          <Alert severity="error">This link is not complete. Open the link in the mail again.</Alert>
        ) : (
          <>
            {confirm.isError && <Alert severity="error">{serverMessage(confirm.error, 'The address could not be confirmed. Please try again.')}</Alert>}
            <Button variant="contained" size="large" onClick={() => confirm.mutate()} disabled={confirm.isPending}>
              {confirm.isPending ? 'Confirming...' : 'Confirm this address'}
            </Button>
          </>
        )}
      </Paper>
    </Box>
  )
}
