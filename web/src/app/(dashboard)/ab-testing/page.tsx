'use client'

import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { Box, Card, CardContent, Typography, Grid, Paper, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Chip, Skeleton, LinearProgress, Button, Dialog, DialogTitle, DialogContent, DialogActions, TextField, MenuItem } from '@mui/material'
import PlayArrowIcon from '@mui/icons-material/PlayArrow'
import StopIcon from '@mui/icons-material/Stop'
import ScienceIcon from '@mui/icons-material/Science'
import { abTestApi } from '@/lib/api-client'
import { formatNumber } from '@/lib/utils'
import { useToast } from '@/hooks/useToast'
import { LoadError } from '@/components/LoadError'
import { EmptyState } from '@/components/EmptyState'

interface ABTest {
  id: string
  name: string
  variant: string
  status: string
  visitors: number
  conversions: number
  conversion_rate: number
  confidence: number
  start_date: string
}

export default function ABTestingPage() {
  const queryClient = useQueryClient()
  const toast = useToast()
  const [openDialog, setOpenDialog] = useState(false)
  const [form, setForm] = useState({ name: '', variant: 'A', start_date: new Date().toISOString().split('T')[0] })

  const { data: testsResponse, isLoading, isError } = useQuery<{ tests: ABTest[] }>({
    queryKey: ['ab-tests'],
    queryFn: async () => {
      return abTestApi.getAll()
    },
  })

  const tests = testsResponse?.tests ?? []

  const createMutation = useMutation({
    mutationFn: (data: typeof form) => abTestApi.create(data as any),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['ab-tests'] })
      setOpenDialog(false)
      setForm({ name: '', variant: 'A', start_date: new Date().toISOString().split('T')[0] })
      toast.success('A/B test created')
    },
    onError: () => toast.error('Failed to create A/B test'),
  })

  const startMutation = useMutation({
    mutationFn: (id: string) => abTestApi.start(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['ab-tests'] })
      toast.success('A/B test started')
    },
    onError: () => toast.error('Failed to start A/B test'),
  })

  const stopMutation = useMutation({
    mutationFn: (id: string) => abTestApi.stop(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['ab-tests'] })
      toast.success('A/B test stopped')
    },
    onError: () => toast.error('Failed to stop A/B test'),
  })

  const getStatusColor = (status: string): 'success' | 'default' | 'warning' => {
    switch (status) {
      case 'running': return 'success'
      case 'completed': return 'default'
      case 'draft': return 'warning'
      default: return 'default'
    }
  }

  const getConfidenceColor = (confidence: number): 'success' | 'warning' | 'info' => {
    if (confidence >= 95) return 'success'
    if (confidence >= 80) return 'warning'
    return 'info'
  }

  const runningTests = tests.filter(t => t.status === 'running')
  const runningNames = new Set(runningTests.map(t => t.name)).size
  const avgConfidence = runningTests.length > 0
    ? runningTests.reduce((sum, t) => sum + t.confidence, 0) / runningTests.length
    : null

  return (
    <Box>
      <Box sx={{ mb: 4, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4" fontWeight="bold">
          A/B Testing
        </Typography>
        <Button variant="contained" onClick={() => setOpenDialog(true)}>Create New Test</Button>
      </Box>

      {isError && <LoadError what="A/B tests" />}

      {/* Running Tests Summary */}
      <Grid container spacing={3} sx={{ mb: 4 }}>
        <Grid item xs={12} sm={4}>
          <Card>
            <CardContent>
              <Typography variant="body2" color="text.secondary" gutterBottom>
                Running Tests
              </Typography>
              <Typography variant="h4" fontWeight="bold" color="success.main">
                {runningNames}
              </Typography>
            </CardContent>
          </Card>
        </Grid>
        <Grid item xs={12} sm={4}>
          <Card>
            <CardContent>
              <Typography variant="body2" color="text.secondary" gutterBottom>
                Total Visitors
              </Typography>
              <Typography variant="h4" fontWeight="bold" color="primary">
                {formatNumber(runningTests.reduce((sum, t) => sum + t.visitors, 0))}
              </Typography>
            </CardContent>
          </Card>
        </Grid>
        <Grid item xs={12} sm={4}>
          <Card>
            <CardContent>
              <Typography variant="body2" color="text.secondary" gutterBottom>
                Avg. Confidence
              </Typography>
              <Typography variant="h4" fontWeight="bold" color="warning.main">
                {avgConfidence === null ? '–' : `${avgConfidence.toFixed(0)}%`}
              </Typography>
            </CardContent>
          </Card>
        </Grid>
      </Grid>

      {/* Active Tests */}
      <Card sx={{ mb: 4 }}>
        <CardContent>
          <Typography variant="h6" fontWeight="bold" sx={{ mb: 2 }}>
            Active Tests
          </Typography>
          {isLoading ? (
            <Skeleton height={200} />
          ) : isError ? null : runningTests.length === 0 ? (
            <Typography variant="body2" color="text.secondary">No tests are running.</Typography>
          ) : (
            <Grid container spacing={2}>
              {runningTests.slice(0, 4).map((test) => (
                <Grid item xs={12} sm={6} key={test.id}>
                  <Paper sx={{ p: 2, bgcolor: 'grey.50' }}>
                    <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', mb: 2 }}>
                      <Typography fontWeight="medium">{test.name}</Typography>
                      <Chip label={`Variant ${test.variant}`} size="small" color="primary" />
                    </Box>
                    <Grid container spacing={2}>
                      <Grid item xs={6}>
                        <Typography variant="body2" color="text.secondary">Visitors</Typography>
                        <Typography fontWeight="bold">{formatNumber(test.visitors)}</Typography>
                      </Grid>
                      <Grid item xs={6}>
                        <Typography variant="body2" color="text.secondary">Conversions</Typography>
                        <Typography fontWeight="bold">{formatNumber(test.conversions)}</Typography>
                      </Grid>
                      <Grid item xs={6}>
                        <Typography variant="body2" color="text.secondary">Conv. Rate</Typography>
                        <Typography fontWeight="bold" color="success.main">{test.conversion_rate}%</Typography>
                      </Grid>
                      <Grid item xs={6}>
                        <Typography variant="body2" color="text.secondary">Confidence</Typography>
                        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                          <LinearProgress
                            variant="determinate"
                            value={test.confidence}
                            sx={{ width: 60, height: 6, borderRadius: 3 }}
                            color={getConfidenceColor(test.confidence)}
                          />
                          <Typography fontWeight="bold">{test.confidence}%</Typography>
                        </Box>
                      </Grid>
                    </Grid>
                    <Box sx={{ mt: 2, display: 'flex', gap: 1 }}>
                      <Button size="small" variant="outlined" startIcon={<StopIcon />} onClick={() => stopMutation.mutate(test.id)} disabled={stopMutation.isPending}>
                        Stop
                      </Button>
                    </Box>
                  </Paper>
                </Grid>
              ))}
            </Grid>
          )}
        </CardContent>
      </Card>

      {/* All Tests Table */}
      <Card>
        <CardContent>
          <Typography variant="h6" fontWeight="bold" sx={{ mb: 2 }}>
            All Tests
          </Typography>
          {isLoading ? (
            <Skeleton height={200} />
          ) : isError ? null : tests.length === 0 ? (
            <EmptyState icon={ScienceIcon} title="No A/B tests yet" description="Create a test to compare two variants." actionLabel="Create New Test" onAction={() => setOpenDialog(true)} />
          ) : (
            <Box sx={{ overflowX: 'auto' }}>
              <TableContainer>
                <Table>
                  <TableHead>
                    <TableRow>
                      <TableCell>Test Name</TableCell>
                      <TableCell>Variant</TableCell>
                      <TableCell>Status</TableCell>
                      <TableCell>Visitors</TableCell>
                      <TableCell>Conversions</TableCell>
                      <TableCell>Conv. Rate</TableCell>
                      <TableCell>Confidence</TableCell>
                      <TableCell>Actions</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {tests.map((test) => (
                      <TableRow key={test.id}>
                        <TableCell>
                          <Typography fontWeight="medium">{test.name}</Typography>
                        </TableCell>
                        <TableCell>
                          <Chip label={test.variant} size="small" color="primary" />
                        </TableCell>
                        <TableCell>
                          <Chip label={test.status} size="small" color={getStatusColor(test.status)} />
                        </TableCell>
                        <TableCell>{formatNumber(test.visitors)}</TableCell>
                        <TableCell>{formatNumber(test.conversions)}</TableCell>
                        <TableCell>{test.conversion_rate}%</TableCell>
                        <TableCell>
                          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                            <LinearProgress
                              variant="determinate"
                              value={test.confidence}
                              sx={{ width: 60, height: 6, borderRadius: 3 }}
                              color={getConfidenceColor(test.confidence)}
                            />
                            <Typography variant="body2">{test.confidence}%</Typography>
                          </Box>
                        </TableCell>
                        <TableCell>
                          {test.status === 'draft' && (
                            <Button size="small" variant="contained" startIcon={<PlayArrowIcon />} onClick={() => startMutation.mutate(test.id)} disabled={startMutation.isPending}>
                              Start
                            </Button>
                          )}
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
        <DialogTitle>Create New Test</DialogTitle>
        <DialogContent>
          <Box sx={{ pt: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
            <TextField label="Test Name" fullWidth required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
            <TextField label="Variant" fullWidth select value={form.variant} onChange={(e) => setForm({ ...form, variant: e.target.value })}>
              <MenuItem value="A">A</MenuItem>
              <MenuItem value="B">B</MenuItem>
            </TextField>
            <TextField label="Start Date" fullWidth required type="date" value={form.start_date} onChange={(e) => setForm({ ...form, start_date: e.target.value })} />
          </Box>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setOpenDialog(false)}>Cancel</Button>
          <Button variant="contained" onClick={() => createMutation.mutate(form)} disabled={createMutation.isPending || !form.name.trim()}>
            {createMutation.isPending ? 'Creating...' : 'Create'}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  )
}
