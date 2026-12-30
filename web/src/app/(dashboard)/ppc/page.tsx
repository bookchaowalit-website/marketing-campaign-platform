'use client'

import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import {
  Box, Card, CardContent, Typography, Table, TableBody, TableCell, TableContainer,
  TableHead, TableRow, Chip, Button, Dialog, DialogTitle, DialogContent, DialogActions,
  TextField, MenuItem, Tabs, Tab, Skeleton, IconButton, Grid, TableSortLabel
} from '@mui/material'
import AddIcon from '@mui/icons-material/Add'
import PlayArrowIcon from '@mui/icons-material/PlayArrow'
import PauseIcon from '@mui/icons-material/Pause'
import BarChartIcon from '@mui/icons-material/BarChart'
import CloudIcon from '@mui/icons-material/Cloud'
import SyncIcon from '@mui/icons-material/Sync'
import { adsApi } from '@/lib/api-client'
import { useToast } from '@/hooks/useToast'
import { TabPanel } from '@/components/TabPanel'
import { EmptyState } from '@/components/EmptyState'
import { LoadError } from '@/components/LoadError'
import { formatCurrency, formatNumber } from '@/lib/utils'

const PLATFORM_OPTIONS = [
  { value: 'google_ads', label: 'Google Ads' },
  { value: 'facebook_ads', label: 'Facebook Ads' },
  { value: 'tiktok_ads', label: 'TikTok Ads' },
  { value: 'linkedin_ads', label: 'LinkedIn Ads' },
  { value: 'twitter_ads', label: 'Twitter Ads' },
]

const platformLabel = (code: string) => PLATFORM_OPTIONS.find((opt) => opt.value === code)?.label ?? code

export default function PPCPage() {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [tabValue, setTabValue] = useState(0)
  const [orderBy, setOrderBy] = useState('name')
  const [order, setOrder] = useState<'asc' | 'desc'>('asc')

  // Dialog states
  const [openPlatformDialog, setOpenPlatformDialog] = useState(false)
  const [openCampaignDialog, setOpenCampaignDialog] = useState(false)
  const [platformForm, setPlatformForm] = useState({ platform: '', account_id: '' })
  const [campaignForm, setCampaignForm] = useState({
    name: '', platform_id: '', budget: '', targeting: '', start_date: '', end_date: '',
  })

  const { data: platformsData, isLoading: platformsLoading, isError: platformsFailed } = useQuery({
    queryKey: ['ads-platforms'],
    queryFn: () => adsApi.getPlatforms(),
  })

  const { data: campaignsData, isLoading: campaignsLoading, isError: campaignsFailed } = useQuery({
    queryKey: ['ads-campaigns'],
    queryFn: () => adsApi.getCampaigns(),
  })

  const platforms: any[] = platformsData?.platforms ?? []
  const campaigns: any[] = (campaignsData?.campaigns ?? []).map((c: any) => ({
    ...c,
    platform: platformLabel(platforms.find((p) => p.id === c.platform_id)?.platform ?? '') || '–',
  }))

  const connectPlatformMutation = useMutation({
    mutationFn: async (data: typeof platformForm) => {
      return adsApi.connectPlatform(data)
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['ads-platforms'] })
      setOpenPlatformDialog(false)
      setPlatformForm({ platform: '', account_id: '' })
      toast.success('Platform connected successfully')
    },
    onError: () => toast.error('Failed to connect platform'),
  })

  const createCampaignMutation = useMutation({
    mutationFn: async (data: typeof campaignForm) => {
      // The server wants targeting as an object and dates only when set.
      let targeting: Record<string, unknown> | undefined
      if (data.targeting.trim()) {
        try {
          const parsed = JSON.parse(data.targeting)
          targeting = parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? parsed : { description: data.targeting }
        } catch {
          targeting = { description: data.targeting }
        }
      }
      return adsApi.createCampaign({
        name: data.name,
        platform_id: data.platform_id,
        budget: Number(data.budget),
        targeting,
        start_date: data.start_date || undefined,
        end_date: data.end_date || undefined,
      })
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['ads-campaigns'] })
      setOpenCampaignDialog(false)
      setCampaignForm({ name: '', platform_id: '', budget: '', targeting: '', start_date: '', end_date: '' })
      toast.success('Campaign created successfully')
    },
    onError: () => toast.error('Failed to create campaign'),
  })

  const pauseMutation = useMutation({
    mutationFn: async (id: string) => adsApi.pauseCampaign(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['ads-campaigns'] })
      toast.success('Campaign paused')
    },
    onError: () => toast.error('Failed to pause campaign'),
  })

  const activateMutation = useMutation({
    mutationFn: async (id: string) => adsApi.activateCampaign(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['ads-campaigns'] })
      toast.success('Campaign activated')
    },
    onError: () => toast.error('Failed to activate campaign'),
  })

  const syncMutation = useMutation({
    mutationFn: async (id: string) => adsApi.syncCampaign(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['ads-campaigns'] })
      toast.success('Campaign sync started')
    },
    onError: () => toast.error('Failed to sync campaign'),
  })

  const getStatusColor = (status: string): 'success' | 'warning' | 'default' | 'info' => {
    switch (status) {
      case 'active': return 'success'
      case 'paused': return 'warning'
      case 'completed': return 'default'
      case 'draft': return 'info'
      default: return 'default'
    }
  }

  const handleSort = (field: string) => {
    if (orderBy === field) {
      setOrder(order === 'asc' ? 'desc' : 'asc')
    } else {
      setOrderBy(field)
      setOrder('asc')
    }
  }

  const sortedCampaigns = [...campaigns].sort((a, b) => {
    const aVal = a[orderBy as keyof typeof a]
    const bVal = b[orderBy as keyof typeof b]
    if (typeof aVal === 'string' && typeof bVal === 'string') {
      return order === 'asc' ? aVal.localeCompare(bVal) : bVal.localeCompare(aVal)
    }
    if (typeof aVal === 'number' && typeof bVal === 'number') {
      return order === 'asc' ? aVal - bVal : bVal - aVal
    }
    return 0
  })

  const getPlatformColor = (platform: string): 'primary' | 'secondary' | 'success' | 'warning' | 'info' => {
    switch (platform) {
      case 'Google Ads': return 'primary'
      case 'Facebook Ads': return 'secondary'
      case 'TikTok Ads': return 'warning'
      case 'LinkedIn Ads': return 'info'
      case 'Twitter Ads': return 'success'
      default: return 'primary'
    }
  }

  return (
    <Box>
      {/* Header */}
      <Box sx={{ mb: 4, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4" fontWeight="bold">
          PPC / Paid Ads
        </Typography>
        <Button
          variant="contained"
          startIcon={<AddIcon />}
          onClick={() => setOpenCampaignDialog(true)}
        >
          New Campaign
        </Button>
      </Box>

      {/* Tabs */}
      <Box sx={{ borderBottom: 1, borderColor: 'divider' }}>
        <Tabs value={tabValue} onChange={(e, v) => setTabValue(v)}>
          <Tab label="Platforms" />
          <Tab label="Campaigns" />
        </Tabs>
      </Box>

      {/* Platforms Tab */}
      <TabPanel value={tabValue} index={0}>
        <Card>
          <CardContent>
            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
              <Typography variant="h6" fontWeight="bold">Connected Platforms</Typography>
              <Button startIcon={<AddIcon />} onClick={() => setOpenPlatformDialog(true)}>
                Connect Platform
              </Button>
            </Box>
            {platformsFailed && <LoadError what="ad platforms" />}
            {platformsLoading ? <Skeleton height={200} /> : platformsFailed ? null : (
              <Box sx={{ overflowX: 'auto' }}>
                <TableContainer>
                  <Table>
                    <TableHead>
                      <TableRow>
                        <TableCell>Platform</TableCell>
                        <TableCell>Account ID</TableCell>
                        <TableCell>Status</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {platforms.length === 0 ? (
                        <TableRow>
                          <TableCell colSpan={3} align="center">
                            <EmptyState icon={CloudIcon} title="No platforms connected" description="Connect your first ad platform to start managing PPC campaigns." actionLabel="Connect Platform" onAction={() => setOpenPlatformDialog(true)} />
                          </TableCell>
                        </TableRow>
                      ) : (
                        platforms.map((platform: any) => (
                          <TableRow key={platform.id} hover>
                            <TableCell>
                              <Chip label={platformLabel(platform.platform)} size="small" color={getPlatformColor(platformLabel(platform.platform))} />
                            </TableCell>
                            <TableCell>{platform.account_id || '-'}</TableCell>
                            <TableCell>
                              <Chip label={platform.status} size="small" color={platform.status === 'connected' ? 'success' : 'default'} />
                            </TableCell>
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
      </TabPanel>

      {/* Campaigns Tab */}
      <TabPanel value={tabValue} index={1}>
        <Card>
          <CardContent>
            {campaignsFailed && <LoadError what="ad campaigns" />}
            {campaignsLoading ? <Skeleton height={300} /> : campaignsFailed ? null : (
              <Box sx={{ overflowX: 'auto' }}>
                <TableContainer>
                  <Table>
                    <TableHead>
                      <TableRow>
                        <TableCell sx={{ minWidth: 150 }}>
                          <TableSortLabel active={orderBy === 'name'} direction={order} onClick={() => handleSort('name')}>Name</TableSortLabel>
                        </TableCell>
                        <TableCell>Platform</TableCell>
                        <TableCell>
                          <TableSortLabel active={orderBy === 'budget'} direction={order} onClick={() => handleSort('budget')}>Budget</TableSortLabel>
                        </TableCell>
                        <TableCell>
                          <TableSortLabel active={orderBy === 'spent'} direction={order} onClick={() => handleSort('spent')}>Spent</TableSortLabel>
                        </TableCell>
                        <TableCell>Impressions</TableCell>
                        <TableCell>
                          <TableSortLabel active={orderBy === 'clicks'} direction={order} onClick={() => handleSort('clicks')}>Clicks</TableSortLabel>
                        </TableCell>
                        <TableCell>
                          <TableSortLabel active={orderBy === 'conversions'} direction={order} onClick={() => handleSort('conversions')}>Conversions</TableSortLabel>
                        </TableCell>
                        <TableCell>
                          <TableSortLabel active={orderBy === 'ctr'} direction={order} onClick={() => handleSort('ctr')}>CTR</TableSortLabel>
                        </TableCell>
                        <TableCell>Status</TableCell>
                        <TableCell>Actions</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {sortedCampaigns.length === 0 ? (
                        <TableRow>
                          <TableCell colSpan={10} align="center">
                            <EmptyState icon={BarChartIcon} title="No campaigns found" description="Create your first PPC campaign to start tracking ad performance." actionLabel="New Campaign" onAction={() => setOpenCampaignDialog(true)} />
                          </TableCell>
                        </TableRow>
                      ) : (
                        sortedCampaigns.map((campaign: any) => (
                          <TableRow key={campaign.id} hover>
                            <TableCell>
                              <Typography fontWeight="medium">{campaign.name}</Typography>
                            </TableCell>
                            <TableCell>
                              <Chip label={campaign.platform} size="small" color={getPlatformColor(campaign.platform)} />
                            </TableCell>
                            <TableCell>{formatCurrency(campaign.budget)}</TableCell>
                            <TableCell>{formatCurrency(campaign.spent)}</TableCell>
                            <TableCell>{formatNumber(campaign.impressions)}</TableCell>
                            <TableCell>{formatNumber(campaign.clicks)}</TableCell>
                            <TableCell>{campaign.conversions}</TableCell>
                            <TableCell>{Number(campaign.ctr ?? 0).toFixed(2)}%</TableCell>
                            <TableCell>
                              <Chip label={campaign.status} size="small" color={getStatusColor(campaign.status)} />
                            </TableCell>
                            <TableCell>
                              {campaign.status === 'active' ? (
                                <IconButton size="small" onClick={() => pauseMutation.mutate(campaign.id)} title="Pause" aria-label="Pause campaign">
                                  <PauseIcon fontSize="small" />
                                </IconButton>
                              ) : (
                                <IconButton size="small" onClick={() => activateMutation.mutate(campaign.id)} title="Activate" aria-label="Activate campaign">
                                  <PlayArrowIcon fontSize="small" />
                                </IconButton>
                              )}
                              <IconButton size="small" onClick={() => syncMutation.mutate(campaign.id)} title="Sync" aria-label="Sync campaign">
                                <SyncIcon fontSize="small" />
                              </IconButton>
                            </TableCell>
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
      </TabPanel>

      {/* Connect Platform Dialog */}
      <Dialog open={openPlatformDialog} onClose={() => setOpenPlatformDialog(false)} maxWidth="sm" fullWidth>
        <DialogTitle>Connect Ad Platform</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField
              label="Platform"
              fullWidth
              select
              value={platformForm.platform}
              onChange={(e) => setPlatformForm({ ...platformForm, platform: e.target.value })}
            >
              {PLATFORM_OPTIONS.map((opt) => (
                <MenuItem key={opt.value} value={opt.value}>{opt.label}</MenuItem>
              ))}
            </TextField>
            <TextField
              label="Account ID"
              fullWidth
              value={platformForm.account_id}
              onChange={(e) => setPlatformForm({ ...platformForm, account_id: e.target.value })}
            />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setOpenPlatformDialog(false)}>Cancel</Button>
          <Button variant="contained" onClick={() => connectPlatformMutation.mutate(platformForm)}
            disabled={connectPlatformMutation.isPending || !platformForm.platform || !platformForm.account_id.trim()}>
            {connectPlatformMutation.isPending ? 'Connecting...' : 'Connect'}
          </Button>
        </DialogActions>
      </Dialog>

      {/* New Campaign Dialog */}
      <Dialog open={openCampaignDialog} onClose={() => setOpenCampaignDialog(false)} maxWidth="sm" fullWidth>
        <DialogTitle>New Ad Campaign</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField
              label="Campaign Name"
              fullWidth
              required
              value={campaignForm.name}
              onChange={(e) => setCampaignForm({ ...campaignForm, name: e.target.value })}
            />
            <TextField
              label="Connected platform"
              fullWidth
              select
              required
              value={campaignForm.platform_id}
              onChange={(e) => setCampaignForm({ ...campaignForm, platform_id: e.target.value })}
              helperText={platforms.length === 0 ? 'Connect an ad platform first.' : undefined}
            >
              {platforms.map((p) => (
                <MenuItem key={p.id} value={p.id}>{platformLabel(p.platform)} ({p.account_id})</MenuItem>
              ))}
            </TextField>
            <TextField
              label="Budget"
              fullWidth
              type="number"
              inputProps={{ min: 0 }}
              value={campaignForm.budget}
              onChange={(e) => setCampaignForm({ ...campaignForm, budget: e.target.value })}
            />
            <TextField
              label="Targeting (JSON or description)"
              fullWidth
              multiline
              rows={2}
              value={campaignForm.targeting}
              onChange={(e) => setCampaignForm({ ...campaignForm, targeting: e.target.value })}
            />
            <Grid container spacing={2}>
              <Grid item xs={6}>
                <TextField
                  label="Start Date"
                  fullWidth
                  type="date"
                  InputLabelProps={{ shrink: true }}
                  value={campaignForm.start_date}
                  onChange={(e) => setCampaignForm({ ...campaignForm, start_date: e.target.value })}
                />
              </Grid>
              <Grid item xs={6}>
                <TextField
                  label="End Date"
                  fullWidth
                  type="date"
                  InputLabelProps={{ shrink: true }}
                  value={campaignForm.end_date}
                  onChange={(e) => setCampaignForm({ ...campaignForm, end_date: e.target.value })}
                />
              </Grid>
            </Grid>
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setOpenCampaignDialog(false)}>Cancel</Button>
          <Button variant="contained" onClick={() => createCampaignMutation.mutate(campaignForm)}
            disabled={createCampaignMutation.isPending || !campaignForm.name.trim() || !campaignForm.platform_id || !campaignForm.budget || Number(campaignForm.budget) <= 0}>
            {createCampaignMutation.isPending ? 'Creating...' : 'Create Campaign'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
