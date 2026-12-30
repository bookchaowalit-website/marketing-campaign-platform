'use client'

import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Box, Card, CardContent, Typography, Grid, Paper, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Chip, Skeleton, LinearProgress, TextField, Button, Alert } from '@mui/material'
import SearchIcon from '@mui/icons-material/Search'
import { seoApi } from '@/lib/api-client'
import { formatNumber } from '@/lib/utils'
import { LoadError } from '@/components/LoadError'
import { EmptyState } from '@/components/EmptyState'

const DOMAIN_KEY = 'seo-domain'

const orDash = (value: number | null | undefined, format: (n: number) => string = (n) => n.toString()) =>
  value === null || value === undefined ? '–' : format(value)

export default function SEOPage() {
  // The domain the user typed last time, kept in this browser.
  const saved = typeof window === 'undefined' ? '' : (localStorage.getItem(DOMAIN_KEY) ?? '')
  const [domainInput, setDomainInput] = useState(saved)
  const [domain, setDomain] = useState(saved)

  const saveDomain = () => {
    const value = domainInput.trim()
    if (value) localStorage.setItem(DOMAIN_KEY, value)
    else localStorage.removeItem(DOMAIN_KEY)
    setDomain(value)
  }

  const { data: sourcesData, isLoading: sourcesLoading, isError: sourcesFailed } = useQuery({
    queryKey: ['seo-sources'],
    queryFn: () => seoApi.getSources(),
  })
  const noSource = !sourcesLoading && !sourcesFailed && (sourcesData?.sources ?? []).length === 0
  const ready = domain !== '' && !!sourcesData && !noSource

  const { data: metricsData, isLoading: metricsLoading, isError: metricsFailed } = useQuery({
    queryKey: ['seo-metrics', domain],
    queryFn: () => seoApi.getMetrics(domain),
    enabled: ready,
  })

  const { data: keywordsData, isLoading: keywordsLoading, isError: keywordsFailed } = useQuery({
    queryKey: ['seo-keywords', domain],
    queryFn: () => seoApi.getKeywords(domain),
    enabled: ready,
  })

  const metrics = metricsData?.metrics
  const keywords = keywordsData?.keywords ?? []

  const stats = [
    { label: 'Organic Traffic', value: orDash(metrics?.organic_traffic, formatNumber), color: 'success.main' },
    { label: 'Keywords Tracked', value: orDash(metrics?.keywords), color: 'primary.main' },
    { label: 'Avg. Position', value: orDash(metrics?.avg_position, (n) => n.toFixed(1)), color: 'secondary.main' },
    { label: 'Domain Authority', value: orDash(metrics?.domain_authority), color: 'warning.main' },
  ]

  return (
    <Box>
      <Box sx={{ mb: 4, display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <Typography variant="h4" fontWeight="bold">
          SEO & SEM Analytics
        </Typography>
        <Typography variant="body2" color="text.secondary">
          Search engine optimization metrics
        </Typography>
      </Box>

      <Box sx={{ mb: 3, display: 'flex', gap: 1 }}>
        <TextField
          size="small"
          label="Your domain"
          placeholder="yourdomain.com"
          value={domainInput}
          onChange={(e) => setDomainInput(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') saveDomain() }}
          sx={{ width: 280 }}
        />
        <Button variant="contained" onClick={saveDomain} sx={{ flexShrink: 0 }}>Show metrics</Button>
      </Box>

      {sourcesFailed && <LoadError what="the SEO data sources" />}
      {noSource && (
        <Alert severity="info" sx={{ mb: 2 }}>
          No SEO data source is connected yet. Ahrefs and Semrush are not available yet.
        </Alert>
      )}

      {domain === '' && !noSource && !sourcesFailed && (
        <EmptyState icon={SearchIcon} title="Enter your domain" description="Type your domain above to see its SEO metrics and keyword rankings." />
      )}

      {ready && (
        <>
          {metricsFailed && <LoadError what="SEO metrics" />}

          {/* Stats Grid */}
          {!metricsFailed && (
            <Grid container spacing={3} sx={{ mb: 4 }}>
              {stats.map((stat, i) => (
                <Grid item xs={12} sm={6} md={3} key={i}>
                  <Card>
                    <CardContent>
                      {metricsLoading ? (
                        <Skeleton height={60} />
                      ) : (
                        <>
                          <Typography variant="body2" color="text.secondary" gutterBottom>
                            {stat.label}
                          </Typography>
                          <Typography variant="h4" fontWeight="bold" sx={{ color: stat.color }}>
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

          {/* Backlink Profile */}
          {!metricsFailed && (
            <Card sx={{ mb: 4 }}>
              <CardContent>
                <Typography variant="h6" fontWeight="bold" gutterBottom>
                  Backlink Profile
                </Typography>
                {metricsLoading ? (
                  <Skeleton height={100} />
                ) : (
                  <Grid container spacing={2}>
                    <Grid item xs={6}>
                      <Paper sx={{ p: 2, textAlign: 'center', bgcolor: 'grey.50' }}>
                        <Typography variant="h5" fontWeight="bold" color="primary">
                          {orDash(metrics?.backlinks, formatNumber)}
                        </Typography>
                        <Typography variant="body2" color="text.secondary">
                          Total Backlinks
                        </Typography>
                      </Paper>
                    </Grid>
                    <Grid item xs={6}>
                      <Paper sx={{ p: 2, textAlign: 'center', bgcolor: 'grey.50' }}>
                        <Typography variant="h5" fontWeight="bold" color="primary">
                          {orDash(metrics?.referring_domains, formatNumber)}
                        </Typography>
                        <Typography variant="body2" color="text.secondary">
                          Referring Domains
                        </Typography>
                      </Paper>
                    </Grid>
                  </Grid>
                )}
              </CardContent>
            </Card>
          )}

          {/* Keyword Rankings */}
          <Card>
            <CardContent>
              <Typography variant="h6" fontWeight="bold" sx={{ mb: 2 }}>
                Keyword Rankings
              </Typography>
              {keywordsFailed && <LoadError what="keyword rankings" />}
              {keywordsLoading ? (
                <Skeleton height={200} />
              ) : keywordsFailed ? null : keywords.length === 0 ? (
                <EmptyState icon={SearchIcon} title="No keywords yet" description="The data source returned no keyword rankings for this domain." />
              ) : (
                <Box sx={{ overflowX: 'auto' }}>
                  <TableContainer>
                    <Table>
                      <TableHead>
                        <TableRow>
                          <TableCell>Keyword</TableCell>
                          <TableCell>Position</TableCell>
                          <TableCell>Volume</TableCell>
                          <TableCell>Difficulty</TableCell>
                        </TableRow>
                      </TableHead>
                      <TableBody>
                        {keywords.map((kw, i) => (
                          <TableRow key={i}>
                            <TableCell>
                              <Typography fontWeight="medium">{kw.keyword}</Typography>
                            </TableCell>
                            <TableCell>
                              {kw.position === null ? '–' : (
                                <Chip
                                  label={`#${kw.position}`}
                                  size="small"
                                  color={kw.position <= 10 ? 'success' : kw.position <= 20 ? 'warning' : 'default'}
                                />
                              )}
                            </TableCell>
                            <TableCell>{orDash(kw.search_volume, formatNumber)}</TableCell>
                            <TableCell>
                              {kw.difficulty === null ? '–' : (
                                <Box sx={{ display: 'flex', alignItems: 'center', gap: 1 }}>
                                  <LinearProgress
                                    variant="determinate"
                                    value={kw.difficulty}
                                    sx={{ width: 60, height: 6, borderRadius: 3 }}
                                    color={kw.difficulty >= 70 ? 'error' : kw.difficulty >= 40 ? 'warning' : 'success'}
                                  />
                                  <Typography variant="body2">{kw.difficulty}</Typography>
                                </Box>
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
        </>
      )}
    </Box>
  )
}
