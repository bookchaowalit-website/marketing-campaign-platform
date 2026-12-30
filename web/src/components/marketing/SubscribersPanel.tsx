'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert, Box, Button, Card, CardContent, Checkbox, Chip, Dialog, DialogActions, DialogContent, DialogTitle,
  FormControlLabel, MenuItem, Skeleton, Table, TableBody, TableCell, TableContainer, TableHead, TablePagination,
  TableRow, TextField, Typography,
} from '@mui/material'
import AddIcon from '@mui/icons-material/Add'
import PeopleIcon from '@mui/icons-material/People'
import { EmptyState } from '@/components/EmptyState'
import { useToast } from '@/hooks/useToast'
import { marketingApi } from '@/lib/marketing-features-api'
import { consentComplete, consentLabel, consentRequest, emptyConsent, serverMessage } from '@/lib/campaign-rules'
import type { EmailList, EmailSubscriber } from '@/types/marketing-features'

const PAGE_SIZE = 20

function ConsentFields({ value, onChange }: { value: typeof emptyConsent; onChange: (value: typeof emptyConsent) => void }) {
  return (
    <>
      <TextField
        label="Where they agreed" fullWidth required value={value.source}
        onChange={(e) => onChange({ ...value, source: e.target.value })}
        inputProps={{ maxLength: 100 }} helperText="For example: signup form, event, phone call"
      />
      <TextField
        label="Version of the wording" fullWidth required value={value.wording}
        onChange={(e) => onChange({ ...value, wording: e.target.value })}
        inputProps={{ maxLength: 50 }} helperText="Which text they agreed to"
      />
      <TextField
        label="When they agreed" type="datetime-local" fullWidth required value={value.time}
        onChange={(e) => onChange({ ...value, time: e.target.value })}
        InputLabelProps={{ shrink: true }}
      />
    </>
  )
}

export function SubscribersPanel({ lists }: { lists: EmailList[] }) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [page, setPage] = useState(0)
  const [adding, setAdding] = useState(false)
  const [person, setPerson] = useState({ email: '', first_name: '', last_name: '', list_id: '' })
  const [agreed, setAgreed] = useState(false)
  const [recordFor, setRecordFor] = useState<EmailSubscriber | null>(null)
  const [consent, setConsent] = useState(emptyConsent)

  const { data, isPending, isError, refetch } = useQuery({
    queryKey: ['email-subscribers', page],
    queryFn: () => marketingApi.getSubscribers(PAGE_SIZE, page * PAGE_SIZE),
  })

  const close = () => {
    setAdding(false)
    setRecordFor(null)
    setAgreed(false)
    setConsent(emptyConsent)
    setPerson({ email: '', first_name: '', last_name: '', list_id: '' })
  }
  const saved = (message: string) => {
    queryClient.invalidateQueries({ queryKey: ['email-subscribers'] })
    queryClient.invalidateQueries({ queryKey: ['email-lists'] })
    close()
    toast.success(message)
  }

  const add = useMutation({
    mutationFn: () => marketingApi.addSubscriber({
      email: person.email,
      first_name: person.first_name,
      last_name: person.last_name,
      list_ids: person.list_id ? [person.list_id] : [],
      consent: agreed ? consentRequest(consent) : undefined,
    }),
    onSuccess: (added) => saved(added.consent_state === 'withdrawn'
      ? 'Saved. This person unsubscribed before and gets no mail.'
      : 'Subscriber saved'),
    onError: (error) => toast.error(serverMessage(error, 'The subscriber was not saved')),
  })
  const record = useMutation({
    mutationFn: () => marketingApi.recordConsent(recordFor!.id, consentRequest(consent)),
    onSuccess: () => saved('Consent recorded'),
    onError: (error) => toast.error(serverMessage(error, 'The consent was not recorded')),
  })

  const subscribers = data?.subscribers ?? []

  return (
    <Card>
      <CardContent>
        <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
          <Typography variant="h6" fontWeight="bold">Subscribers</Typography>
          <Button variant="outlined" startIcon={<AddIcon />} onClick={() => setAdding(true)}>Add subscriber</Button>
        </Box>
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          Only people with recorded consent get campaign mail. Someone who unsubscribed cannot be added back.
        </Typography>

        {isPending ? <Skeleton height={200} /> : isError ? (
          <Alert severity="error" action={<Button color="inherit" size="small" onClick={() => refetch()}>Try again</Button>}>
            The subscribers could not be loaded.
          </Alert>
        ) : subscribers.length === 0 ? (
          <EmptyState icon={PeopleIcon} title="No subscribers yet" description="Add a person and record how they agreed to get mail." actionLabel="Add subscriber" onAction={() => setAdding(true)} />
        ) : (
          <>
            <TableContainer sx={{ overflowX: 'auto' }}>
              <Table size="small">
                <TableHead>
                  <TableRow>
                    <TableCell>Email</TableCell>
                    <TableCell>Consent</TableCell>
                    <TableCell>Name</TableCell>
                    <TableCell>Evidence</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {subscribers.map((s) => (
                    <TableRow key={s.id} hover>
                      <TableCell sx={{ wordBreak: 'break-word', minWidth: 140 }}>{s.email}</TableCell>
                      <TableCell>
                        <Chip size="small" {...consentLabel(s)} />
                        {s.consent_state === 'unknown' && (
                          <Button size="small" onClick={() => setRecordFor(s)} aria-label={`Record consent of ${s.email}`}>Record</Button>
                        )}
                      </TableCell>
                      <TableCell>{`${s.first_name} ${s.last_name}`.trim() || '-'}</TableCell>
                      <TableCell>
                        {s.consent_at
                          ? `${s.consent_source}, ${s.consent_wording_version}, ${new Date(s.consent_at).toLocaleDateString()}`
                          : '-'}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </TableContainer>
            <TablePagination
              component="div" count={data?.total ?? 0} page={page} rowsPerPage={PAGE_SIZE}
              rowsPerPageOptions={[PAGE_SIZE]} onPageChange={(_, next) => setPage(next)}
            />
          </>
        )}
      </CardContent>

      <Dialog open={adding} onClose={close} maxWidth="sm" fullWidth>
        <DialogTitle>Add subscriber</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label="Email" type="email" fullWidth required value={person.email} onChange={(e) => setPerson({ ...person, email: e.target.value })} />
            <TextField label="First name" fullWidth value={person.first_name} onChange={(e) => setPerson({ ...person, first_name: e.target.value })} />
            <TextField label="Last name" fullWidth value={person.last_name} onChange={(e) => setPerson({ ...person, last_name: e.target.value })} />
            <TextField label="List" select fullWidth value={person.list_id} onChange={(e) => setPerson({ ...person, list_id: e.target.value })}>
              <MenuItem value="">No list</MenuItem>
              {lists.map((list) => <MenuItem key={list.id} value={list.id}>{list.name}</MenuItem>)}
            </TextField>
            <FormControlLabel
              control={<Checkbox checked={agreed} onChange={(e) => setAgreed(e.target.checked)} />}
              label="This person agreed to get marketing mail"
            />
            {agreed && <ConsentFields value={consent} onChange={setConsent} />}
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={close}>Cancel</Button>
          <Button variant="contained" onClick={() => add.mutate()} disabled={add.isPending || !person.email.trim() || (agreed && !consentComplete(consent))}>
            {add.isPending ? 'Saving...' : 'Save'}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={recordFor !== null} onClose={close} maxWidth="sm" fullWidth>
        <DialogTitle>Record consent</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <Typography sx={{ wordBreak: 'break-word' }}>{recordFor?.email}</Typography>
            <ConsentFields value={consent} onChange={setConsent} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={close}>Cancel</Button>
          <Button variant="contained" onClick={() => record.mutate()} disabled={record.isPending || !consentComplete(consent)}>
            {record.isPending ? 'Saving...' : 'Record consent'}
          </Button>
        </DialogActions>
      </Dialog>
    </Card>
  )
}
