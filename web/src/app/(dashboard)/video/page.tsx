'use client'

import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import {
  Box, Card, CardContent, Typography, Table, TableBody, TableCell, TableContainer,
  TableHead, TableRow, Chip, Button, Dialog, DialogTitle, DialogContent, DialogActions,
  TextField, Skeleton, MenuItem
} from '@mui/material'
import AddIcon from '@mui/icons-material/Add'
import VideoLibraryIcon from '@mui/icons-material/VideoLibrary'
import { unifiedCampaignApi } from '@/lib/api-client'
import { useToast } from '@/hooks/useToast'
import { EmptyState } from '@/components/EmptyState'
import { formatCurrency, formatNumber } from '@/lib/utils'
import { LoadError } from '@/components/LoadError'

export default function VideoMarketingPage() {
  const queryClient = useQueryClient()
  const toast = useToast()

  const [openDialog, setOpenDialog] = useState(false)
  const [campaignForm, setCampaignForm] = useState({
    name: '', channel: 'video_youtube', description: '',
  })

  const { data: allCampaigns, isLoading, isError } = useQuery({
    queryKey: ['video-campaigns'],
    queryFn: async () => {
      // Fetch from each video channel using the API's channel filter parameter
      const [youtubeRes, vimeoRes, webinarRes] = await Promise.all([
        unifiedCampaignApi.getAll('video_youtube', undefined, 50, 0),
        unifiedCampaignApi.getAll('video_vimeo', undefined, 50, 0),
        unifiedCampaignApi.getAll('webinar', undefined, 50, 0),
      ])
      return {
        campaigns: [
          ...(youtubeRes.campaigns ?? []),
          ...(vimeoRes.campaigns ?? []),
          ...(webinarRes.campaigns ?? []),
        ],
      }
    },
  })

  const campaigns = allCampaigns?.campaigns ?? []

  const createMutation = useMutation({
    mutationFn: async (data: typeof campaignForm) => {
      return unifiedCampaignApi.create({
        name: data.name,
        description: data.description,
        channel: data.channel,
        channel_category: 'online',
      })
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['video-campaigns'] })
      setOpenDialog(false)
      setCampaignForm({ name: '', channel: 'video_youtube', description: '' })
      toast.success('Video campaign created successfully')
    },
    onError: () => toast.error('Failed to create video campaign'),
  })

  const getStatusColor = (status: string): 'success' | 'warning' | 'default' | 'info' => {
    switch (status) {
      case 'active': case 'published': case 'live': return 'success'
      case 'draft': case 'pending': return 'warning'
      case 'completed': return 'default'
      case 'scheduled': return 'info'
      default: return 'default'
    }
  }

  const getChannelColor = (channel: string): 'primary' | 'secondary' | 'success' | 'warning' | 'info' => {
    switch (channel) {
      case 'video_youtube': return 'primary'
      case 'video_vimeo': return 'secondary'
      case 'webinar': return 'success'
      default: return 'info'
    }
  }

  const getChannelLabel = (channel: string) => {
    switch (channel) {
      case 'video_youtube': return 'YouTube'
      case 'video_vimeo': return 'Vimeo'
      case 'webinar': return 'Webinar'
      default: return channel
    }
  }

  return (
    <Box>
      {/* Header */}
      <Box sx={{ mb: 4, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4" fontWeight="bold">
          Video Marketing
        </Typography>
        <Button
          variant="contained"
          startIcon={<AddIcon />}
          onClick={() => setOpenDialog(true)}
        >
          New Video Campaign
        </Button>
      </Box>

      {/* Campaigns Table */}
      <Card>
        <CardContent>
          {isError && <LoadError what="video campaigns" />}
          {isLoading ? <Skeleton height={300} /> : isError ? null : (
            <Box sx={{ overflowX: 'auto' }}>
              <TableContainer>
                <Table>
                  <TableHead>
                    <TableRow>
                      <TableCell>Name</TableCell>
                      <TableCell>Description</TableCell>
                      <TableCell>Platform</TableCell>
                      <TableCell>Status</TableCell>
                      <TableCell>Impressions</TableCell>
                      <TableCell>Clicks</TableCell>
                      <TableCell>Conversions</TableCell>
                      <TableCell>Spent</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {campaigns.length === 0 ? (
                      <TableRow>
                        <TableCell colSpan={8} align="center">
                          <EmptyState icon={VideoLibraryIcon} title="No video campaigns found" description="Create your first video campaign to start reaching viewers." actionLabel="New Video Campaign" onAction={() => setOpenDialog(true)} />
                        </TableCell>
                      </TableRow>
                    ) : (
                      campaigns.map((campaign: any) => (
                        <TableRow key={campaign.id} hover>
                          <TableCell>
                            <Typography fontWeight="medium">{campaign.name}</Typography>
                          </TableCell>
                          <TableCell>{campaign.description || '-'}</TableCell>
                          <TableCell>
                            <Chip
                              label={getChannelLabel(campaign.channel)}
                              size="small"
                              color={getChannelColor(campaign.channel)}
                            />
                          </TableCell>
                          <TableCell>
                            <Chip label={campaign.status} size="small" color={getStatusColor(campaign.status)} />
                          </TableCell>
                          <TableCell>{formatNumber(campaign.impressions ?? 0)}</TableCell>
                          <TableCell>{formatNumber(campaign.clicks ?? 0)}</TableCell>
                          <TableCell>{formatNumber(campaign.conversions ?? 0)}</TableCell>
                          <TableCell>{formatCurrency(campaign.spent ?? 0)}</TableCell>
                        </TableRow>
                      ))
                    )}
                  </TableBody>
                </Table>
              </TableContainer>
            </Box>
          )}
        </CardContent>
      </Card>

      {/* New Video Campaign Dialog */}
      <Dialog open={openDialog} onClose={() => setOpenDialog(false)} maxWidth="sm" fullWidth>
        <DialogTitle>New Video Campaign</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField
              label="Campaign Name"
              fullWidth
              value={campaignForm.name}
              onChange={(e) => setCampaignForm({ ...campaignForm, name: e.target.value })}
            />
            <TextField
              label="Platform"
              fullWidth
              select
              value={campaignForm.channel}
              onChange={(e) => setCampaignForm({ ...campaignForm, channel: e.target.value })}
            >
              <MenuItem value="video_youtube">YouTube</MenuItem>
              <MenuItem value="video_vimeo">Vimeo</MenuItem>
              <MenuItem value="webinar">Webinar</MenuItem>
            </TextField>
            <TextField
              label="Description"
              fullWidth
              multiline
              rows={3}
              value={campaignForm.description}
              onChange={(e) => setCampaignForm({ ...campaignForm, description: e.target.value })}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setOpenDialog(false)}>Cancel</Button>
          <Button variant="contained" onClick={() => createMutation.mutate(campaignForm)}
            disabled={createMutation.isPending || !campaignForm.name.trim()}>
            {createMutation.isPending ? 'Creating...' : 'Create Campaign'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
