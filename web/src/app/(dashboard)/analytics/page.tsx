'use client'

import { useQuery } from '@tanstack/react-query'
import { Box, Card, CardContent, Typography, Grid, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Skeleton, LinearProgress, Button } from '@mui/material'
import DownloadIcon from '@mui/icons-material/Download'
import BarChartIcon from '@mui/icons-material/BarChart'
import { analyticsApi } from '@/lib/api-client'
import { exportToCSV } from '@/lib/export'
import { formatCurrency, formatNumber } from '@/lib/utils'
import { LoadError } from '@/components/LoadError'
import { EmptyState } from '@/components/EmptyState'

export default function AnalyticsPage() {
  const { data: summary, isLoading: summaryLoading, isError: summaryFailed } = useQuery({
    queryKey: ['analytics-summary'],
    queryFn: () => analyticsApi.getSummary(),
  })

  const { data: channelsData, isLoading: channelsLoading, isError: channelsFailed } = useQuery({
    queryKey: ['analytics-channels'],
    queryFn: () => analyticsApi.getChannels(),
  })

  const { data: funnelData, isLoading: funnelLoading, isError: funnelFailed } = useQuery({
    queryKey: ['analytics-funnel'],
    queryFn: () => analyticsApi.getConversionFunnel(),
  })

  const channels = channelsData ?? []
  const funnel = funnelData ?? []

  const stats = [
    { label: 'Impressions', value: formatNumber(summary?.impressions ?? 0), color: 'primary.main' },
    { label: 'Clicks', value: formatNumber(summary?.clicks ?? 0), color: 'secondary.main' },
    { label: 'Click Rate', value: `${(summary?.click_rate ?? 0).toFixed(2)}%`, color: 'info.main' },
    { label: 'Conversions', value: formatNumber(summary?.conversions ?? 0), color: 'success.main' },
    { label: 'Conversion Rate', value: `${(summary?.conversion_rate ?? 0).toFixed(2)}%`, color: 'warning.main' },
    { label: 'Spend', value: formatCurrency(summary?.spend ?? 0), color: 'error.main' },
  ]

  const totalClicks = channels.reduce((sum, c) => sum + c.clicks, 0)
  const share = (clicks: number) => (totalClicks > 0 ? (clicks / totalClicks) * 100 : 0)

  const handleExportChannels = () => {
    const data = channels.map(c => ({
      channel: c.name,
      impressions: c.impressions,
      clicks: c.clicks,
      conversions: c.conversions,
      spend: c.spend,
      conversion_rate: `${c.rate}%`,
      share: `${share(c.clicks).toFixed(1)}%`,
    }))
    exportToCSV(data, 'analytics_channels')
  }

  const handleExportFunnel = () => {
    const data = funnel.map(f => ({
      stage: f.stage,
      count: f.count,
      percentage: `${f.percent}%`,
    }))
    exportToCSV(data, 'conversion_funnel')
  }

  return (
    <Box>
      <Box sx={{ mb: 4, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4" fontWeight="bold">
          Analytics Dashboard
        </Typography>
        <Box sx={{ display: 'flex', gap: 1 }}>
          <Button
            variant="outlined"
            startIcon={<DownloadIcon />}
            onClick={handleExportChannels}
            disabled={channels.length === 0}
          >
            Export Channels
          </Button>
          <Button
            variant="outlined"
            startIcon={<DownloadIcon />}
            onClick={handleExportFunnel}
            disabled={funnel.length === 0}
          >
            Export Funnel
          </Button>
        </Box>
      </Box>

      {summaryFailed && <LoadError what="the analytics summary" />}

      {/* Stats Grid */}
      {!summaryFailed && (
        <Grid container spacing={3} sx={{ mb: 4 }}>
          {stats.map((stat, i) => (
            <Grid item xs={12} sm={6} md={2} key={i}>
              <Card>
                <CardContent>
                  {summaryLoading ? (
                    <Skeleton height={60} />
                  ) : (
                    <>
                      <Typography variant="body2" color="text.secondary" gutterBottom>
                        {stat.label}
                      </Typography>
                      <Typography variant="h5" fontWeight="bold" sx={{ color: stat.color }}>
                        {stat.value}
                      </Typography>
                    </>
                  )}
                </CardContent>
              </Card>
            </Grid>
          ))}
        </Grid>
      )}

      {/* Traffic by Channel */}
      <Card sx={{ mb: 4 }}>
        <CardContent>
          <Typography variant="h6" fontWeight="bold" sx={{ mb: 2 }}>
            Performance by Channel
          </Typography>
          {channelsFailed && <LoadError what="channels" />}
          {channelsLoading ? (
            <Skeleton height={200} />
          ) : channelsFailed ? null : channels.length === 0 ? (
            <EmptyState icon={BarChartIcon} title="No channel data yet" description="Channels appear once campaigns record results." />
          ) : (
            <Box sx={{ overflowX: 'auto' }}>
              <TableContainer>
                <Table>
                  <TableHead>
                    <TableRow>
                      <TableCell>Channel</TableCell>
                      <TableCell>Impressions</TableCell>
                      <TableCell>Clicks</TableCell>
                      <TableCell>Conversions</TableCell>
                      <TableCell>Spend</TableCell>
                      <TableCell>Conv. Rate</TableCell>
                      <TableCell>Share of clicks</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {channels.map((channel, i) => (
                      <TableRow key={i}>
                        <TableCell>
                          <Typography fontWeight="medium">{channel.name}</Typography>
                        </TableCell>
                        <TableCell>{formatNumber(channel.impressions)}</TableCell>
                        <TableCell>{formatNumber(channel.clicks)}</TableCell>
                        <TableCell>{formatNumber(channel.conversions)}</TableCell>
                        <TableCell>{formatCurrency(channel.spend)}</TableCell>
                        <TableCell>{channel.rate}%</TableCell>
                        <TableCell>
                          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                            <LinearProgress
                              variant="determinate"
                              value={share(channel.clicks)}
                              sx={{ width: 80, height: 8, borderRadius: 4 }}
                            />
                            <Typography variant="body2">
                              {share(channel.clicks).toFixed(1)}%
                            </Typography>
                          </Box>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </TableContainer>
            </Box>
          )}
        </CardContent>
      </Card>

      {/* Conversion Funnel */}
      <Card>
        <CardContent>
          <Typography variant="h6" fontWeight="bold" sx={{ mb: 2 }}>
            Conversion Funnel
          </Typography>
          {funnelFailed && <LoadError what="the conversion funnel" />}
          {funnelLoading ? (
            <Skeleton height={200} />
          ) : funnelFailed ? null : funnel.length === 0 ? (
            <EmptyState icon={BarChartIcon} title="No funnel data yet" description="The funnel appears once campaigns record impressions and clicks." />
          ) : (
            <Box sx={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
              {funnel.map((step, i) => (
                <Box key={i} sx={{ display: 'flex', alignItems: 'center', gap: 2 }}>
                  <Typography sx={{ width: 120, fontWeight: 'medium' }}>{step.stage}</Typography>
                  <Box sx={{ flex: 1 }}>
                    <LinearProgress
                      variant="determinate"
                      value={step.percent}
                      sx={{ height: 24, borderRadius: 2 }}
                    />
                  </Box>
                  <Box sx={{ width: 120, textAlign: 'right' }}>
                    <Typography fontWeight="bold">{formatNumber(step.count)}</Typography>
                    <Typography variant="body2" color="text.secondary">({step.percent}%)</Typography>
                  </Box>
                </Box>
              ))}
            </Box>
          )}
        </CardContent>
      </Card>
    </Box>
  )
}
