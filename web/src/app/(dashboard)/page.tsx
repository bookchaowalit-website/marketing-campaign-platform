'use client'

import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useAuth } from '@/hooks/useAuth'
import { useToast } from '@/hooks/useToast'
import { alpha, Box, Card, CardContent, Typography, Grid, Paper, LinearProgress, Chip, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, IconButton, Skeleton, Button } from '@mui/material'
import PlayArrowIcon from '@mui/icons-material/PlayArrow'
import PauseIcon from '@mui/icons-material/Pause'
import EditIcon from '@mui/icons-material/Edit'
import DeleteIcon from '@mui/icons-material/Delete'
import AddIcon from '@mui/icons-material/Add'
import TrendingUpIcon from '@mui/icons-material/TrendingUp'
import TrendingDownIcon from '@mui/icons-material/TrendingDown'
import { dashboardApi, campaignApi, type DashboardData } from '@/lib/api-client'
import { CustomBarChart, CustomPieChart } from '@/components/charts'
import { ConfirmDialog, useConfirmDialog } from '@/components/ConfirmDialog'
import { useRouter } from 'next/navigation'
import { formatCurrency, formatNumber } from '@/lib/utils'
import { paletteColor } from '@/lib/palette'
import { LoadError } from '@/components/LoadError'
import { EmptyState } from '@/components/EmptyState'
import CampaignIcon from '@mui/icons-material/Campaign'

interface Campaign {
  id: string
  name: string
  type: string
  status: string
  budget: number
  spent: number
  impressions: number
  clicks: number
  conversions: number
  ctr: number
  conversion_rate: number
  budget_utilization: number
}

export default function DashboardPage() {
  const { user } = useAuth()
  const toast = useToast()
  const router = useRouter()
  const queryClient = useQueryClient()
  const confirmDialog = useConfirmDialog()

  const { data: dashboard, isLoading: dashboardLoading, isError: dashboardFailed } = useQuery<DashboardData>({
    queryKey: ['dashboard'],
    queryFn: () => dashboardApi.getOverview(),
    staleTime: 5 * 60 * 1000, // 5 minutes
  })

  const { data: campaignsResponse, isLoading: campaignsLoading, isError: campaignsFailed } = useQuery({
    queryKey: ['campaigns-list'],
    queryFn: () => campaignApi.getAll(10, 0),
    staleTime: 5 * 60 * 1000,
  })

  const campaigns = campaignsResponse?.campaigns ?? []
  const byType = dashboard?.by_type ?? []
  const topChannels = dashboard?.top_channels ?? []
  const revenueRecorded = dashboard?.revenue_recorded === true

  // Mutations for campaign actions
  const pauseMutation = useMutation({
    mutationFn: (id: string) => campaignApi.pause(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['campaigns-list'] })
      toast.success('Campaign paused')
    },
    onError: () => toast.error('Failed to pause campaign'),
  })

  const activateMutation = useMutation({
    mutationFn: (id: string) => campaignApi.activate(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['campaigns-list'] })
      toast.success('Campaign activated')
    },
    onError: () => toast.error('Failed to activate campaign'),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: string) => campaignApi.delete(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['campaigns-list'] })
      toast.success('Campaign deleted')
    },
    onError: () => toast.error('Failed to delete campaign'),
  })

  const stats = [
    { label: 'Total Revenue', value: revenueRecorded ? formatCurrency(dashboard?.total_revenue ?? 0) : '–', color: 'success.main', icon: TrendingUpIcon },
    { label: 'Total Spend', value: formatCurrency(dashboard?.total_spend ?? 0), color: 'error.main', icon: TrendingDownIcon },
    { label: 'ROI', value: revenueRecorded ? `${(dashboard?.roi ?? 0).toFixed(1)}%` : '–', color: 'info.main', icon: TrendingUpIcon },
    { label: 'Conversion Rate', value: `${(dashboard?.conversion_rate ?? 0).toFixed(2)}%`, color: 'secondary.main', icon: TrendingUpIcon },
  ]

  const getStatusColor = (status: string): 'success' | 'warning' | 'default' | 'info' => {
    switch (status) {
      case 'active': return 'success'
      case 'paused': return 'warning'
      case 'completed': return 'default'
      case 'draft': return 'info'
      default: return 'default'
    }
  }

  const getTypeColor = (type: string): 'primary' | 'success' | 'secondary' | 'warning' | 'info' => {
    switch (type) {
      case 'SEM': return 'primary'
      case 'SEO': return 'success'
      case 'Social': return 'secondary'
      case 'Email': return 'warning'
      case 'Display': return 'info'
      default: return 'primary'
    }
  }

  return (
    <Box>
      {/* Header */}
      <Box sx={{ mb: 4, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Box>
          <Typography variant="h4" fontWeight="bold">
            Dashboard Overview
          </Typography>
          <Typography variant="body2" color="text.secondary">
            Welcome back, {user?.full_name || user?.email?.split('@')[0] || 'User'}
          </Typography>
        </Box>
        <Button variant="contained" startIcon={<AddIcon />} onClick={() => router.push('/campaigns')} aria-label="Create new campaign">
          New Campaign
        </Button>
      </Box>

      {dashboardFailed && <LoadError what="the dashboard figures" />}
      {!dashboardLoading && !dashboardFailed && !revenueRecorded && (
        <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
          No revenue recorded yet
        </Typography>
      )}

      {/* Stats Grid */}
      <Grid container spacing={3} sx={{ mb: 4 }}>
        {stats.map((stat, i) => (
          <Grid item xs={12} sm={6} md={3} key={i}>
            <Card sx={{ height: '100%' }}>
              <CardContent>
                {dashboardLoading ? (
                  <Skeleton height={80} />
                ) : (
                  <Box sx={{ display: 'flex', alignItems: 'flex-start', justifyContent: 'space-between' }}>
                    <Box>
                      <Typography variant="body2" color="text.secondary" gutterBottom>
                        {stat.label}
                      </Typography>
                      <Typography variant="h4" fontWeight="bold" sx={{ color: stat.color }}>
                        {stat.value}
                      </Typography>
                      <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
                        {dashboard?.active_campaigns ?? 0} active campaigns
                      </Typography>
                    </Box>
                    <Box sx={{
                      p: 1,
                      borderRadius: 2,
                      bgcolor: (theme) => alpha(paletteColor(theme.palette, stat.color), 0.15),
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center'
                    }}>
                      <stat.icon sx={{ color: stat.color }} />
                    </Box>
                  </Box>
                )}
              </CardContent>
            </Card>
          </Grid>
        ))}
      </Grid>

      {/* Charts Row */}
      <Grid container spacing={3} sx={{ mb: 4 }}>
        <Grid item xs={12} md={8}>
          <Card sx={{ height: '100%' }}>
            <CardContent>
              <Typography variant="h6" fontWeight="bold" sx={{ mb: 2 }}>
                Campaign Performance by Type
              </Typography>
              {dashboardLoading ? (
                <Skeleton height={250} />
              ) : byType.length === 0 ? (
                <EmptyState icon={CampaignIcon} title="No campaign data yet" description="Performance by type appears once campaigns have results." />
              ) : (
                <CustomBarChart
                  data={byType}
                  bars={[
                    { dataKey: 'conversions', color: '#2563eb', name: 'Conversions' },
                    { dataKey: 'spend', color: '#f59e0b', name: 'Spend ($)' },
                  ]}
                  height={250}
                />
              )}
            </CardContent>
          </Card>
        </Grid>
        <Grid item xs={12} md={4}>
          <Card sx={{ height: '100%' }}>
            <CardContent>
              <Typography variant="h6" fontWeight="bold" sx={{ mb: 2 }}>
                Traffic by Channel
              </Typography>
              {dashboardLoading ? (
                <Skeleton height={250} />
              ) : topChannels.length === 0 ? (
                <EmptyState icon={CampaignIcon} title="No clicks yet" description="Channels appear once campaigns record clicks." />
              ) : (
                <CustomPieChart
                  data={topChannels}
                  height={280}
                  innerRadius={50}
                  outerRadius={90}
                />
              )}
            </CardContent>
          </Card>
        </Grid>
      </Grid>

      {/* Campaigns Table */}
      <Card>
        <CardContent>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
            <Typography variant="h6" fontWeight="bold">
              Recent Campaigns
            </Typography>
            <Button size="small" variant="outlined" onClick={() => router.push('/campaigns')}>
              View All
            </Button>
          </Box>
          {campaignsFailed && <LoadError what="campaigns" />}
          {campaignsLoading ? (
            <Skeleton height={200} />
          ) : campaignsFailed ? null : campaigns.length === 0 ? (
            <EmptyState icon={CampaignIcon} title="No campaigns yet" description="Create a campaign to see it here." actionLabel="New Campaign" onAction={() => router.push('/campaigns')} />
          ) : (
            <TableContainer>
              <Table>
                <TableHead>
                  <TableRow>
                    <TableCell>Campaign</TableCell>
                    <TableCell>Type</TableCell>
                    <TableCell>Status</TableCell>
                    <TableCell>Budget</TableCell>
                    <TableCell>Spent</TableCell>
                    <TableCell>Progress</TableCell>
                    <TableCell>CTR</TableCell>
                    <TableCell>Conversions</TableCell>
                    <TableCell>Actions</TableCell>
                  </TableRow>
                </TableHead>
                <TableBody>
                  {campaigns.slice(0, 5).map((campaign) => (
                    <TableRow key={campaign.id} hover>
                      <TableCell>
                        <Typography fontWeight="medium">{campaign.name}</Typography>
                      </TableCell>
                      <TableCell>
                        <Chip label={campaign.type} size="small" color={getTypeColor(campaign.type)} />
                      </TableCell>
                      <TableCell>
                        <Chip label={campaign.status} size="small" color={getStatusColor(campaign.status)} />
                      </TableCell>
                      <TableCell>{formatCurrency(campaign.budget)}</TableCell>
                      <TableCell>{formatCurrency(campaign.spent)}</TableCell>
                      <TableCell>
                        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                          <LinearProgress
                            variant="determinate"
                            value={campaign.budget_utilization}
                            sx={{ width: 80, height: 8, borderRadius: 4 }}
                            color={campaign.budget_utilization > 90 ? 'error' : campaign.budget_utilization > 70 ? 'warning' : 'success'}
                          />
                          <Typography variant="body2">
                            {campaign.budget_utilization.toFixed(0)}%
                          </Typography>
                        </Box>
                      </TableCell>
                      <TableCell>{campaign.ctr.toFixed(2)}%</TableCell>
                      <TableCell>{formatNumber(campaign.conversions)}</TableCell>
                      <TableCell>
                        <IconButton size="small" onClick={() => router.push(`/campaigns?edit=${campaign.id}`)} aria-label={`Edit campaign ${campaign.name}`}>
                          <EditIcon fontSize="small" />
                        </IconButton>
                        <IconButton size="small" onClick={() => {
                          if (campaign.status === 'active') {
                            pauseMutation.mutate(campaign.id)
                          } else {
                            activateMutation.mutate(campaign.id)
                          }
                        }} aria-label={campaign.status === 'active' ? 'Pause campaign' : 'Activate campaign'}>
                          {campaign.status === 'active' ? <PauseIcon fontSize="small" /> : <PlayArrowIcon fontSize="small" />}
                        </IconButton>
                        <IconButton size="small" color="error" onClick={() => {
                          confirmDialog.showConfirm(
                            'Delete Campaign',
                            `Are you sure you want to delete "${campaign.name}"? This action cannot be undone.`,
                            () => deleteMutation.mutate(campaign.id)
                          )
                        }} aria-label={`Delete campaign ${campaign.name}`}>
                          <DeleteIcon fontSize="small" />
                        </IconButton>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </TableContainer>
          )}
        </CardContent>
      </Card>

      <ConfirmDialog
        open={confirmDialog.dialogProps.open}
        title={confirmDialog.dialogProps.title}
        message={confirmDialog.dialogProps.message}
        onConfirm={confirmDialog.dialogProps.onConfirm as () => void}
        onCancel={confirmDialog.dialogProps.onCancel}
        isLoading={confirmDialog.dialogProps.isLoading}
      />
    </Box>
  )
}
