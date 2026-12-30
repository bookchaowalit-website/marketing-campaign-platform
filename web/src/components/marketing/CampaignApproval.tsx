'use client'

import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Box, Button, Chip, Dialog, DialogActions, DialogContent, DialogTitle, TextField, Typography,
} from '@mui/material'
import { useToast } from '@/hooks/useToast'
import { ConfirmDialog } from '@/components/ConfirmDialog'
import { campaignApprovalApi, type ApprovalStep, type CampaignKind } from '@/lib/api-client'
import { campaignActions, campaignStatus, serverMessage, type CampaignAction } from '@/lib/campaign-rules'
import type { CampaignApprovalInfo } from '@/types/marketing-features'

type Campaign = CampaignApprovalInfo & { id: string; name: string; status: string }

/** The state of a campaign, and who approved it or why it was rejected. */
export function CampaignStatus({ campaign }: { campaign: Campaign }) {
  const { label, color } = campaignStatus(campaign.status)
  return (
    <Box sx={{ minWidth: 130 }}>
      <Chip label={label} size="small" color={color} />
      {campaign.approved_at && (
        <Typography variant="caption" color="text.secondary" display="block">
          Approved by {campaign.approved_by_name || 'a removed account'}, {new Date(campaign.approved_at).toLocaleDateString()}
        </Typography>
      )}
      {campaign.status === 'rejected' && campaign.rejection_reason && (
        <Typography variant="caption" color="error" display="block" sx={{ wordBreak: 'break-word' }}>
          {campaign.rejection_reason}
        </Typography>
      )}
    </Box>
  )
}

const done: Record<ApprovalStep | 'send', string> = {
  submit: 'Submitted for approval', approve: 'Campaign approved', reject: 'Campaign rejected', send: 'Campaign sent',
}

const labels: Record<CampaignAction, string> = {
  edit: 'Edit', submit: 'Submit', approve: 'Approve', reject: 'Reject', send: 'Send',
}

/** The steps that fit the state. The server checks every one of them again. */
export function CampaignActions({ kind, campaign, canApprove, queryKey, onEdit, send }: {
  kind: CampaignKind
  campaign: Campaign
  canApprove: boolean
  queryKey: string
  onEdit: () => void
  send: (id: string) => Promise<unknown>
}) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [asking, setAsking] = useState<CampaignAction | null>(null)
  const [reason, setReason] = useState('')

  const step = useMutation({
    mutationFn: (action: ApprovalStep | 'send') =>
      action === 'send' ? send(campaign.id) : campaignApprovalApi.step(kind, campaign.id, action, reason.trim()),
    onSuccess: (_, action) => {
      setAsking(null)
      setReason('')
      toast.success(done[action])
    },
    onError: (error) => {
      setAsking(null)
      toast.error(serverMessage(error, 'That did not work. Reload the page and try again.'))
    },
    // Also after a refusal: somebody else may have changed the campaign.
    onSettled: () => {
      queryClient.invalidateQueries({ queryKey: [queryKey] })
      queryClient.invalidateQueries({ queryKey: ['notifications'] })
    },
  })

  const start = (action: CampaignAction) => {
    if (action === 'edit') onEdit()
    else if (action === 'submit') step.mutate('submit')
    else setAsking(action)
  }

  return (
    <>
      <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 0.5 }}>
        {campaignActions(campaign.status, canApprove).map((action) => (
          <Button
            key={action} size="small" disabled={step.isPending} onClick={() => start(action)}
            color={action === 'reject' ? 'error' : 'primary'}
            variant={action === 'approve' || action === 'send' ? 'contained' : 'text'}
            aria-label={`${labels[action]} ${campaign.name}`}
          >
            {labels[action]}
          </Button>
        ))}
      </Box>

      <ConfirmDialog
        open={asking === 'approve'} severity="info" title="Approve campaign" confirmText="Approve" isLoading={step.isPending}
        message={`"${campaign.name}" may then be sent as it is now. Any edit needs a new approval.`}
        onConfirm={() => step.mutate('approve')} onCancel={() => setAsking(null)}
      />
      <ConfirmDialog
        open={asking === 'send'} title="Send campaign" confirmText="Send now" isLoading={step.isPending}
        message={`"${campaign.name}" goes to everybody on its lists who may get it. This cannot be undone.`}
        onConfirm={() => step.mutate('send')} onCancel={() => setAsking(null)}
      />
      <Dialog open={asking === 'reject'} onClose={() => setAsking(null)} maxWidth="sm" fullWidth>
        <DialogTitle>Reject campaign</DialogTitle>
        <DialogContent>
          <TextField
            label="What must change" fullWidth required multiline minRows={3} sx={{ mt: 1 }} value={reason}
            onChange={(e) => setReason(e.target.value)} inputProps={{ maxLength: 1000 }}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setAsking(null)}>Cancel</Button>
          <Button variant="contained" color="error" disabled={!reason.trim() || step.isPending} onClick={() => step.mutate('reject')}>
            Reject
          </Button>
        </DialogActions>
      </Dialog>
    </>
  )
}
