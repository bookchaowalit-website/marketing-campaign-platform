'use client'

import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert, Box, Button, Dialog, DialogActions, DialogContent, DialogTitle, FormControl, InputLabel, MenuItem, Select,
  Skeleton, TextField, Typography,
} from '@mui/material'
import { useToast } from '@/hooks/useToast'
import { marketingApi } from '@/lib/marketing-features-api'
import {
  budgetProblem, campaignForm, campaignRequest, emptyCampaign, serverMessage, utmProblems, type CampaignForm,
} from '@/lib/campaign-rules'
import type { EmailList } from '@/types/marketing-features'

const utmFields = [
  { name: 'utm_source', label: 'Source', help: 'For example: newsletter' },
  { name: 'utm_medium', label: 'Medium', help: 'For example: email' },
  { name: 'utm_campaign', label: 'Campaign', help: 'product_yyyymm_topic' },
  { name: 'utm_content', label: 'Content (optional)', help: 'Which link or version' },
] as const

/** Creates a campaign, or edits the one with this ID. */
export function EmailCampaignDialog({ id, lists, onClose }: { id: string | null; lists: EmailList[]; onClose: () => void }) {
  const campaign = useQuery({
    queryKey: ['email-campaigns', id],
    queryFn: () => marketingApi.getEmailCampaign(id!),
    enabled: id !== null,
    // What is edited must be the campaign as it is now.
    staleTime: 0,
    gcTime: 0,
  })
  return (
    <Dialog open onClose={onClose} maxWidth="md" fullWidth>
      <DialogTitle>{id ? 'Edit email campaign' : 'New Email Campaign'}</DialogTitle>
      {id === null ? <Form id={null} start={emptyCampaign} lists={lists} onClose={onClose} />
        : campaign.isError ? (
          <DialogContent>
            <Alert severity="error" action={<Button color="inherit" size="small" onClick={() => campaign.refetch()}>Try again</Button>}>
              The campaign could not be loaded.
            </Alert>
          </DialogContent>
        ) : !campaign.data ? <DialogContent><Skeleton height={300} /></DialogContent>
          : <Form id={id} start={campaignForm(campaign.data)} approved={campaign.data.status === 'approved' || campaign.data.status === 'awaiting_approval'} lists={lists} onClose={onClose} />}
    </Dialog>
  )
}

function Form({ id, start, approved = false, lists, onClose }: {
  id: string | null; start: CampaignForm; approved?: boolean; lists: EmailList[]; onClose: () => void
}) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [form, setForm] = useState(start)
  const set = (change: Partial<CampaignForm>) => setForm((before) => ({ ...before, ...change }))
  const problems = utmProblems(form)
  const budget = budgetProblem(form.planned_budget)

  const save = useMutation({
    mutationFn: () => id
      ? marketingApi.updateEmailCampaign(id, campaignRequest(form))
      : marketingApi.createEmailCampaign(campaignRequest(form)),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['email-campaigns'] })
      onClose()
      toast.success(id ? 'Campaign saved' : 'Campaign created successfully')
    },
    onError: (error) => toast.error(serverMessage(error, 'The campaign was not saved')),
  })

  return (
    <>
      <DialogContent>
        <Box sx={{ pt: 1, display: 'flex', flexDirection: 'column', gap: 2 }}>
          {approved && <Alert severity="info">A change of the content, lists, links or budget returns this campaign to draft. It then needs a new approval.</Alert>}
          <TextField label="Campaign Name" fullWidth required value={form.name} onChange={(e) => set({ name: e.target.value })} />
          <TextField label="Subject Line" fullWidth required value={form.subject} onChange={(e) => set({ subject: e.target.value })} />
          <FormControl fullWidth>
            <InputLabel id="campaign-lists">Select Lists</InputLabel>
            <Select
              multiple labelId="campaign-lists" label="Select Lists" value={form.list_ids}
              onChange={(e) => set({ list_ids: e.target.value as string[] })}
              renderValue={(selected) => selected.map((one) => lists.find((l) => l.id === one)?.name).filter(Boolean).join(', ')}
            >
              {lists.map((list) => (
                <MenuItem key={list.id} value={list.id} sx={{ whiteSpace: 'normal' }}>
                  {list.name} ({list.mailable_count} of {list.subscriber_count} may get mail)
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          <TextField
            label="Content (HTML)" fullWidth multiline rows={8} value={form.html_content}
            onChange={(e) => set({ html_content: e.target.value })} helperText="The unsubscribe link is added to every mail."
          />
          <Typography variant="subtitle2">Link tags (UTM)</Typography>
          <Box sx={{ display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' } }}>
            {utmFields.map((field) => (
              <TextField
                key={field.name} label={field.label} fullWidth value={form[field.name]}
                onChange={(e) => set({ [field.name]: e.target.value })}
                error={Boolean(problems[field.name])} helperText={problems[field.name] ?? field.help}
              />
            ))}
          </Box>
          <TextField
            label="Planned budget" type="number" fullWidth value={form.planned_budget}
            onChange={(e) => set({ planned_budget: e.target.value })} inputProps={{ min: 0, step: '0.01' }}
            error={Boolean(budget)} helperText={budget ?? 'For information only. Nothing is spent.'}
          />
        </Box>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cancel</Button>
        <Button
          variant="contained" onClick={() => save.mutate()}
          disabled={save.isPending || !form.name.trim() || !form.subject.trim() || Boolean(budget) || Object.keys(problems).length > 0}
        >
          {save.isPending ? 'Saving...' : id ? 'Save' : 'Create Campaign'}
        </Button>
      </DialogActions>
    </>
  )
}
