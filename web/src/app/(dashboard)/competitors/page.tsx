'use client'

import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { Box, Card, CardContent, Typography, Grid, Paper, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Chip, Skeleton, LinearProgress, Button, IconButton, Dialog, DialogTitle, DialogContent, DialogActions, TextField, MenuItem } from '@mui/material'
import EditIcon from '@mui/icons-material/Edit'
import BusinessIcon from '@mui/icons-material/Business'
import { competitorApi } from '@/lib/api-client'
import { formatCurrency, formatNumber } from '@/lib/utils'
import { useToast } from '@/hooks/useToast'
import { LoadError } from '@/components/LoadError'
import { EmptyState } from '@/components/EmptyState'

interface Competitor {
  id: string
  competitor_name: string
  domain: string
  type: string
  market_share: number | null
  seo_score: number | null
  sem_spend: number | null
  keywords: number | null
  backlinks: number | null
  social_followers: number | null
}

interface MarketOverview {
  message?: string
  total_competitors?: number
  total_market_share?: number
  average_seo_score?: number
  total_sem_spend?: number
}

const emptyForm = { competitor_name: '', domain: '', type: 'direct' }

// An empty field is a figure nobody knows, not 0.
const figure = (value: string) => (value.trim() === '' ? null : Number(value))

export default function CompetitorsPage() {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [openDialog, setOpenDialog] = useState(false)
  const [editing, setEditing] = useState<Competitor | null>(null)
  const [form, setForm] = useState({ ...emptyForm })
  const [metrics, setMetrics] = useState({ market_share: '', seo_score: '', sem_spend: '', keywords: '', backlinks: '', social_followers: '' })

  const { data: competitorsData, isLoading: competitorsLoading, isError: competitorsFailed } = useQuery<Competitor[]>({
    queryKey: ['competitors'],
    queryFn: async () => {
      return competitorApi.getAll()
    },
  })

  const { data: marketOverview, isLoading: overviewLoading, isError: overviewFailed } = useQuery<MarketOverview>({
    queryKey: ['market-overview'],
    queryFn: async () => {
      return competitorApi.marketOverview()
    },
  })

  const competitors = competitorsData ?? []
  const totalCompetitors = marketOverview?.total_competitors
  const avgShare = totalCompetitors ? (marketOverview?.total_market_share ?? 0) / totalCompetitors : null

  const openAdd = () => {
    setEditing(null)
    setForm({ ...emptyForm })
    setOpenDialog(true)
  }

  const openEdit = (comp: Competitor) => {
    setEditing(comp)
    setForm({ competitor_name: comp.competitor_name, domain: comp.domain, type: comp.type })
    setMetrics({
      market_share: String(comp.market_share ?? ''),
      seo_score: String(comp.seo_score ?? ''),
      sem_spend: String(comp.sem_spend ?? ''),
      keywords: String(comp.keywords ?? ''),
      backlinks: String(comp.backlinks ?? ''),
      social_followers: String(comp.social_followers ?? ''),
    })
    setOpenDialog(true)
  }

  const saveMutation = useMutation({
    mutationFn: async () => {
      if (editing) {
        return competitorApi.update(editing.id, {
          ...form,
          market_share: figure(metrics.market_share),
          seo_score: figure(metrics.seo_score),
          sem_spend: figure(metrics.sem_spend),
          keywords: figure(metrics.keywords),
          backlinks: figure(metrics.backlinks),
          social_followers: figure(metrics.social_followers),
        } as any)
      }
      return competitorApi.create(form as any)
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['competitors'] })
      queryClient.invalidateQueries({ queryKey: ['market-overview'] })
      setOpenDialog(false)
      toast.success(editing ? 'Competitor updated' : 'Competitor added')
    },
    onError: () => toast.error(editing ? 'Failed to update competitor' : 'Failed to add competitor'),
  })

  const getTypeColor = (type: string): 'error' | 'warning' | 'success' => {
    switch (type) {
      case 'direct': return 'error'
      case 'indirect': return 'warning'
      case 'emerging': return 'success'
      default: return 'warning'
    }
  }

  return (
    <Box>
      <Box sx={{ mb: 4, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4" fontWeight="bold">
          Competitor Analysis
        </Typography>
        <Button variant="contained" onClick={openAdd}>Add Competitor</Button>
      </Box>

      {(competitorsFailed || overviewFailed) && <LoadError what="competitors" />}

      {/* Market Overview */}
      <Grid container spacing={3} sx={{ mb: 4 }}>
        <Grid item xs={12} sm={4}>
          <Card>
            <CardContent>
              {overviewLoading ? (
                <Skeleton height={60} />
              ) : (
                <>
                  <Typography variant="body2" color="text.secondary" gutterBottom>
                    Total SEM Spend
                  </Typography>
                  <Typography variant="h4" fontWeight="bold" color="primary">
                    {marketOverview?.total_sem_spend === undefined ? '–' : formatCurrency(marketOverview.total_sem_spend)}
                  </Typography>
                </>
              )}
            </CardContent>
          </Card>
        </Grid>
        <Grid item xs={12} sm={4}>
          <Card>
            <CardContent>
              {overviewLoading ? (
                <Skeleton height={60} />
              ) : (
                <>
                  <Typography variant="body2" color="text.secondary" gutterBottom>
                    Competitors Tracked
                  </Typography>
                  <Typography variant="h4" fontWeight="bold" color="primary">
                    {totalCompetitors ?? '–'}
                  </Typography>
                </>
              )}
            </CardContent>
          </Card>
        </Grid>
        <Grid item xs={12} sm={4}>
          <Card>
            <CardContent>
              {overviewLoading ? (
                <Skeleton height={60} />
              ) : (
                <>
                  <Typography variant="body2" color="text.secondary" gutterBottom>
                    Avg. Market Share
                  </Typography>
                  <Typography variant="h4" fontWeight="bold" color="primary">
                    {avgShare === null ? '–' : `${avgShare.toFixed(1)}%`}
                  </Typography>
                </>
              )}
            </CardContent>
          </Card>
        </Grid>
      </Grid>

      {/* Market Share Visualization */}
      <Card sx={{ mb: 4 }}>
        <CardContent>
          <Typography variant="h6" fontWeight="bold" sx={{ mb: 2 }}>
            Market Share Distribution
          </Typography>
          {competitorsLoading ? (
            <Skeleton height={100} />
          ) : competitorsFailed ? null : competitors.length === 0 ? (
            <Typography variant="body2" color="text.secondary">No competitors yet.</Typography>
          ) : (
            <Grid container spacing={2}>
              {competitors.slice(0, 4).map((comp, i) => (
                <Grid item xs={6} sm={3} key={i}>
                  <Paper sx={{ p: 2, textAlign: 'center', bgcolor: 'grey.50' }}>
                    <Typography variant="h5" fontWeight="bold" color="primary">
                      {comp.market_share ?? '–'}%
                    </Typography>
                    <Typography variant="body2" color="text.secondary">
                      {comp.competitor_name}
                    </Typography>
                    <LinearProgress
                      variant="determinate"
                      value={comp.market_share ?? 0}
                      sx={{ mt: 1, height: 8, borderRadius: 4 }}
                    />
                  </Paper>
                </Grid>
              ))}
            </Grid>
          )}
        </CardContent>
      </Card>

      {/* Competitors Table */}
      <Card>
        <CardContent>
          <Typography variant="h6" fontWeight="bold" sx={{ mb: 2 }}>
            Competitor Details
          </Typography>
          {competitorsLoading ? (
            <Skeleton height={300} />
          ) : competitorsFailed ? null : competitors.length === 0 ? (
            <EmptyState icon={BusinessIcon} title="No competitors yet" description="Add a competitor to start tracking the market." actionLabel="Add Competitor" onAction={openAdd} />
          ) : (
            <Box sx={{ overflowX: 'auto' }}>
              <TableContainer>
                <Table>
                  <TableHead>
                    <TableRow>
                      <TableCell>Competitor</TableCell>
                      <TableCell>Type</TableCell>
                      <TableCell>Market Share</TableCell>
                      <TableCell>SEO Score</TableCell>
                      <TableCell>Keywords</TableCell>
                      <TableCell>Backlinks</TableCell>
                      <TableCell>SEM Spend</TableCell>
                      <TableCell>Social</TableCell>
                      <TableCell>Actions</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {competitors.map((comp) => (
                      <TableRow key={comp.id}>
                        <TableCell>
                          <Typography fontWeight="medium">{comp.competitor_name}</Typography>
                          <Typography variant="caption" color="text.secondary">{comp.domain}</Typography>
                        </TableCell>
                        <TableCell>
                          <Chip label={comp.type} size="small" color={getTypeColor(comp.type)} />
                        </TableCell>
                        <TableCell>{comp.market_share ?? '–'}%</TableCell>
                        <TableCell>
                          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                            <LinearProgress
                              variant="determinate"
                              value={comp.seo_score ?? 0}
                              sx={{ width: 60, height: 6, borderRadius: 3 }}
                              color={(comp.seo_score ?? 0) >= 80 ? 'success' : 'warning'}
                            />
                            <Typography variant="body2">{comp.seo_score ?? '–'}</Typography>
                          </Box>
                        </TableCell>
                        <TableCell>{comp.keywords == null ? '–' : formatNumber(comp.keywords)}</TableCell>
                        <TableCell>{comp.backlinks == null ? '–' : formatNumber(comp.backlinks)}</TableCell>
                        <TableCell>{comp.sem_spend == null ? '–' : formatCurrency(comp.sem_spend)}</TableCell>
                        <TableCell>{comp.social_followers == null ? '–' : formatNumber(comp.social_followers)}</TableCell>
                        <TableCell>
                          <IconButton size="small" onClick={() => openEdit(comp)} title="Edit" aria-label={`Edit competitor ${comp.competitor_name}`}>
                            <EditIcon fontSize="small" />
                          </IconButton>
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

      <Dialog open={openDialog} onClose={() => setOpenDialog(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{editing ? 'Edit Competitor' : 'Add Competitor'}</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label="Competitor Name" fullWidth required value={form.competitor_name} onChange={(e) => setForm({ ...form, competitor_name: e.target.value })} />
            <TextField label="Domain" fullWidth required placeholder="example.com" value={form.domain} onChange={(e) => setForm({ ...form, domain: e.target.value })} />
            <TextField label="Type" fullWidth select value={form.type} onChange={(e) => setForm({ ...form, type: e.target.value })}>
              <MenuItem value="direct">Direct</MenuItem>
              <MenuItem value="indirect">Indirect</MenuItem>
              <MenuItem value="emerging">Emerging</MenuItem>
            </TextField>
            {editing && (
              <>
                <TextField label="Market Share (%)" type="number" fullWidth value={metrics.market_share} onChange={(e) => setMetrics({ ...metrics, market_share: e.target.value })} />
                <TextField label="SEO Score" type="number" fullWidth value={metrics.seo_score} onChange={(e) => setMetrics({ ...metrics, seo_score: e.target.value })} />
                <TextField label="SEM Spend" type="number" fullWidth value={metrics.sem_spend} onChange={(e) => setMetrics({ ...metrics, sem_spend: e.target.value })} />
                <TextField label="Keywords" type="number" fullWidth value={metrics.keywords} onChange={(e) => setMetrics({ ...metrics, keywords: e.target.value })} />
                <TextField label="Backlinks" type="number" fullWidth value={metrics.backlinks} onChange={(e) => setMetrics({ ...metrics, backlinks: e.target.value })} />
                <TextField label="Social Followers" type="number" fullWidth value={metrics.social_followers} onChange={(e) => setMetrics({ ...metrics, social_followers: e.target.value })} />
              </>
            )}
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setOpenDialog(false)}>Cancel</Button>
          <Button variant="contained" onClick={() => saveMutation.mutate()} disabled={saveMutation.isPending || !form.competitor_name.trim() || !form.domain.trim()}>
            {saveMutation.isPending ? 'Saving...' : editing ? 'Update' : 'Add'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
