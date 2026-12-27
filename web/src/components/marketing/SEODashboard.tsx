'use client'

import { useQuery } from '@tanstack/react-query'
import {
  Card,
  CardContent,
  Typography,
  Box,
  Grid,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Chip,
  Button,
  TextField,
  InputAdornment,
  LinearProgress,
} from '@mui/material'
import { Search, TrendingUp, Link } from '@mui/icons-material'
import { seoApi } from '@/lib/api-client'

const DOMAIN = 'yoursite.com' // Can be made configurable

export function SEODashboard() {
  const { data: seoMetrics, isLoading: metricsLoading } = useQuery({
    queryKey: ['seoMetrics', DOMAIN],
    queryFn: async () => (await seoApi.getMetrics(DOMAIN)).metrics,
  })

  const { data: keywords, isLoading: keywordsLoading } = useQuery({
    queryKey: ['seoKeywords', DOMAIN],
    queryFn: async () => (await seoApi.getKeywords(DOMAIN, 50)).keywords,
  })

  // null: the connected source does not know the figure
  const metrics = seoMetrics ? {
    organicTraffic: seoMetrics.organic_traffic,
    keywords: seoMetrics.keywords,
    avgPosition: seoMetrics.avg_position,
    backlinks: seoMetrics.backlinks,
    domainAuthority: seoMetrics.domain_authority,
  } : null

  const keywordsList = keywords ?? []

  const getDifficultyColor = (difficulty: number) => {
    if (difficulty >= 70) return 'error'
    if (difficulty >= 50) return 'warning'
    return 'success'
  }

  const getPositionColor = (position: number) => {
    if (position <= 3) return 'success'
    if (position <= 10) return 'warning'
    return 'default'
  }

  if (metricsLoading || keywordsLoading) {
    return <LinearProgress />
  }

  if (!metrics) {
    return (
      <Card>
        <CardContent>
          <Typography>No SEO data available. Connect a data source in settings.</Typography>
        </CardContent>
      </Card>
    )
  }

  return (
    <Box>
      {/* Search Bar */}
      <Box mb={3}>
        <TextField
          fullWidth
          placeholder="Search keywords, domains, or URLs..."
          variant="outlined"
          InputProps={{
            startAdornment: (
              <InputAdornment position="start">
                <Search />
              </InputAdornment>
            ),
          }}
        />
      </Box>

      {/* Key Metrics */}
      <Grid container spacing={3} mb={3}>
        <Grid item xs={12} sm={6} md={3}>
          <Card>
            <CardContent>
              <Typography variant="body2" color="text.secondary" gutterBottom>
                Organic Traffic
              </Typography>
              <Typography variant="h4" fontWeight="bold">
                {metrics.organicTraffic?.toLocaleString() ?? '–'}
              </Typography>
            </CardContent>
          </Card>
        </Grid>

        <Grid item xs={12} sm={6} md={3}>
          <Card>
            <CardContent>
              <Typography variant="body2" color="text.secondary" gutterBottom>
                Keywords Tracked
              </Typography>
              <Typography variant="h4" fontWeight="bold">
                {metrics.keywords?.toLocaleString() ?? '–'}
              </Typography>
            </CardContent>
          </Card>
        </Grid>

        <Grid item xs={12} sm={6} md={3}>
          <Card>
            <CardContent>
              <Typography variant="body2" color="text.secondary" gutterBottom>
                Avg. Position
              </Typography>
              <Typography variant="h4" fontWeight="bold">
                {metrics.avgPosition?.toFixed(1) ?? '–'}
              </Typography>
            </CardContent>
          </Card>
        </Grid>

        <Grid item xs={12} sm={6} md={3}>
          <Card>
            <CardContent>
              <Typography variant="body2" color="text.secondary" gutterBottom>
                Domain Authority
              </Typography>
              <Typography variant="h4" fontWeight="bold">
                {metrics.domainAuthority ?? '–'}
              </Typography>
            </CardContent>
          </Card>
        </Grid>
      </Grid>

      <Grid container spacing={3}>
        {/* Keywords Table */}
        <Grid item xs={12} md={8}>
          <Card>
            <CardContent>
              <Typography variant="h6" fontWeight="bold" gutterBottom>
                Top Keywords
              </Typography>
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
                    {keywordsList.slice(0, 10).map((item, index) => (
                      <TableRow key={index}>
                        <TableCell>
                          <Typography variant="body2" fontWeight="medium">
                            {item.keyword}
                          </Typography>
                        </TableCell>
                        <TableCell>
                          <Chip
                            label={item.position ?? '–'}
                            size="small"
                            color={item.position ? getPositionColor(item.position) : 'default'}
                          />
                        </TableCell>
                        <TableCell>{item.search_volume?.toLocaleString() ?? '–'}</TableCell>
                        <TableCell>
                          <Chip
                            label={item.difficulty || '-'}
                            size="small"
                            color={item.difficulty ? getDifficultyColor(item.difficulty) : 'default'}
                            variant="outlined"
                          />
                        </TableCell>
                      </TableRow>
                    ))}
                    {keywordsList.length === 0 && (
                      <TableRow>
                        <TableCell colSpan={4} align="center">
                          <Typography color="text.secondary">No keyword data available</Typography>
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </TableContainer>
            </CardContent>
          </Card>
        </Grid>

        {/* Technical SEO */}
        <Grid item xs={12} md={4}>
          <Card>
            <CardContent>
              <Typography variant="h6" fontWeight="bold" gutterBottom>
                Technical SEO
              </Typography>

              <Box sx={{ mt: 3 }}>
                <Box sx={{ display: 'flex', alignItems: 'center', mb: 3 }}>
                  <Link sx={{ mr: 2, color: 'secondary.main' }} />
                  <Box sx={{ flexGrow: 1 }}>
                    <Box sx={{ display: 'flex', justifyContent: 'space-between', mb: 0.5 }}>
                      <Typography variant="body2">Backlinks</Typography>
                      <Typography variant="body2" fontWeight="bold">
                        {metrics.backlinks?.toLocaleString() ?? '–'}
                      </Typography>
                    </Box>
                    <LinearProgress
                      variant="determinate"
                      value={Math.min((metrics.backlinks ?? 0) / 10000 * 100, 100)}
                      sx={{ height: 8, borderRadius: 4 }}
                      color="secondary"
                    />
                  </Box>
                </Box>

                <Box sx={{ display: 'flex', alignItems: 'center' }}>
                  <TrendingUp sx={{ mr: 2, color: 'success.main' }} />
                  <Box sx={{ flexGrow: 1 }}>
                    <Box sx={{ display: 'flex', justifyContent: 'space-between', mb: 0.5 }}>
                      <Typography variant="body2">Domain Authority</Typography>
                      <Typography variant="body2" fontWeight="bold">
                        {metrics.domainAuthority ?? '–'}/100
                      </Typography>
                    </Box>
                    <LinearProgress
                      variant="determinate"
                      value={metrics.domainAuthority ?? 0}
                      sx={{ height: 8, borderRadius: 4 }}
                      color="success"
                    />
                  </Box>
                </Box>
              </Box>
            </CardContent>
          </Card>
        </Grid>
      </Grid>
    </Box>
  )
}
