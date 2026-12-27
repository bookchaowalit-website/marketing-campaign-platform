'use client'

import { useState } from 'react'
import Link from 'next/link'
import { useAuth } from '@/hooks/useAuth'
import { useThemeMode } from '@/hooks/useTheme'
import { useToast } from '@/hooks/useToast'
import { TabPanel } from '@/components/TabPanel'
import { authApi } from '@/lib/api-client'
import {
  Tabs,
  Tab,
  Box,
  Card,
  CardContent,
  Typography,
  TextField,
  Button,
  Avatar,
  Switch,
  FormControlLabel,
  Select,
  MenuItem,
  FormControl,
  InputLabel,
  Divider,
  Grid,
  IconButton,
  Tooltip,
  Alert,
  Snackbar,
  CircularProgress,
  List,
  ListItem,
  ListItemText,
  ListItemAvatar,
  ListItemSecondaryAction,
  Chip,
  InputAdornment,
  } from '@mui/material'
import {
  CloudUpload as CloudUploadIcon,
  Visibility as VisibilityIcon,
  VisibilityOff as VisibilityOffIcon,
  Save as SaveIcon,
  Security as SecurityIcon,
  Notifications as NotificationsIcon,
  Extension as ExtensionIcon,
  Person as PersonIcon,
  Palette as PaletteIcon,
  Language as LanguageIcon,
  AccessTime as AccessTimeIcon,
  CalendarToday as CalendarIcon,
  ListAlt as ListAltIcon,
  CheckCircle as CheckCircleIcon,
  Error as ErrorIcon,
  Warning as WarningIcon,
  LaptopWindows as LaptopIcon,
  PhoneAndroid as PhoneIcon,
  Tablet as TabletIcon,
  OpenInNew as OpenInNewIcon,
  Add as AddIcon,
} from '@mui/icons-material'

// --- Tab definitions ---
interface TabItem {
  label: string
  value: number
  icon: React.ReactElement
}

const settingTabs: TabItem[] = [
  { label: 'Profile', value: 0, icon: <PersonIcon /> },
  { label: 'Security', value: 1, icon: <SecurityIcon /> },
  { label: 'Preferences', value: 2, icon: <PaletteIcon /> },
  { label: 'Notifications', value: 3, icon: <NotificationsIcon /> },
  { label: 'Integrations', value: 4, icon: <ExtensionIcon /> },
]

// --- Password strength helper ---
function getPasswordStrength(password: string): { score: number; label: string; color: string } {
  let score = 0
  if (password.length >= 8) score++
  if (password.length >= 12) score++
  if (/[A-Z]/.test(password)) score++
  if (/[a-z]/.test(password)) score++
  if (/[0-9]/.test(password)) score++
  if (/[^A-Za-z0-9]/.test(password)) score++

  if (score <= 2) return { score, label: 'Weak', color: 'error' }
  if (score <= 3) return { score, label: 'Fair', color: 'warning' }
  if (score <= 4) return { score, label: 'Good', color: 'info' }
  return { score, label: 'Strong', color: 'success' }
}

// --- Section header component ---
function SectionHeader({ title, description }: { title: string; description?: string }) {
  return (
    <Box sx={{ mb: 3 }}>
      <Typography variant="h6" fontWeight="bold" gutterBottom>
        {title}
      </Typography>
      {description && (
        <Typography variant="body2" color="text.secondary">
          {description}
        </Typography>
      )}
    </Box>
  )
}

// --- Settings Card wrapper ---
function SettingsCard({
  title,
  description,
  children,
  sx,
}: {
  title: string
  description?: string
  children: React.ReactNode
  sx?: object
}) {
  return (
    <Card sx={{ mb: 3, ...sx }}>
      <CardContent>
        <SectionHeader title={title} description={description} />
        {children}
      </CardContent>
    </Card>
  )
}

// ============================================================
// Tab 1: Profile
// ============================================================
const serverMessage = (error: unknown, otherwise: string): string =>
  (error as { response?: { data?: { error?: string } } })?.response?.data?.error || otherwise

function ProfileTab() {
  const { user, updateProfile } = useAuth()
  const toast = useToast()
  const [edited, setEdited] = useState<string | null>(null)
  const [saving, setSaving] = useState(false)
  const fullName = edited ?? (user?.full_name || '')

  const handleSave = async () => {
    setSaving(true)
    try {
      await updateProfile(fullName.trim())
      setEdited(null)
      toast.success('Profile saved')
    } catch (error) {
      toast.error(serverMessage(error, 'The profile could not be saved'))
    } finally {
      setSaving(false)
    }
  }

  const initials = fullName
    .split(' ')
    .map((n) => n[0])
    .join('')
    .toUpperCase()
    .slice(0, 2)

  return (
    <Box>
      <SettingsCard title="Personal Information" description="Your account details.">
        <Box sx={{ display: 'flex', alignItems: 'center', gap: 3, mb: 3 }}>
          <Avatar sx={{ width: 96, height: 96, fontSize: '2rem', bgcolor: 'primary.main', color: 'white' }}>
            {initials || '?'}
          </Avatar>
        </Box>
        <Grid container spacing={3}>
          <Grid item xs={12}>
            <TextField fullWidth label="Full Name" value={fullName} onChange={(e) => setEdited(e.target.value)} inputProps={{ maxLength: 100 }} />
          </Grid>
          <Grid item xs={12} sm={6}>
            <TextField fullWidth label="Email" value={user?.email || ''} InputProps={{ readOnly: true }} />
          </Grid>
          <Grid item xs={12} sm={6}>
            <TextField
              fullWidth
              label="Role"
              value={user?.role || ''}
              InputProps={{ readOnly: true }}
              helperText="Contact an administrator to change your role"
            />
          </Grid>
        </Grid>
        <Button
          variant="contained"
          sx={{ mt: 3 }}
          onClick={handleSave}
          disabled={saving || !fullName.trim() || fullName.trim() === user?.full_name}
        >
          {saving ? 'Saving...' : 'Save Changes'}
        </Button>
      </SettingsCard>
    </Box>
  )
}

// ============================================================
// Tab 2: Security
// ============================================================
function SecurityTab() {
  const { changePassword } = useAuth()
  const toast = useToast()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [again, setAgain] = useState('')
  const [saving, setSaving] = useState(false)
  const strength = getPasswordStrength(next)
  const differs = again !== '' && again !== next

  const handleChange = async (event: React.FormEvent) => {
    event.preventDefault()
    setSaving(true)
    try {
      await changePassword(current, next)
      setCurrent('')
      setNext('')
      setAgain('')
      toast.success('Password changed. Your other devices are signed out.')
    } catch (error) {
      toast.error(serverMessage(error, 'The password could not be changed'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Box>
      <SettingsCard title="Password" description="Changing it signs out your other devices.">
        <Box component="form" onSubmit={handleChange} sx={{ display: 'flex', flexDirection: 'column', gap: 2, maxWidth: 480 }}>
          <TextField label="Current password" type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} />
          <TextField
            label="New password"
            type="password"
            autoComplete="new-password"
            value={next}
            onChange={(e) => setNext(e.target.value)}
            helperText={next ? `Strength: ${strength.label}` : 'At least 8 characters'}
          />
          <TextField
            label="New password again"
            type="password"
            autoComplete="new-password"
            value={again}
            onChange={(e) => setAgain(e.target.value)}
            error={differs}
            helperText={differs ? 'The two passwords differ' : ' '}
          />
          <Box sx={{ display: 'flex', flexWrap: 'wrap', gap: 2 }}>
            <Button type="submit" variant="contained" disabled={saving || !current || next.length < 8 || again !== next}>
              {saving ? 'Changing...' : 'Change password'}
            </Button>
            <Button component={Link} href="/forgot-password">
              Forgot it?
            </Button>
          </Box>
        </Box>
      </SettingsCard>
    </Box>
  )
}

// ============================================================
// Tab 3: Preferences
// ============================================================
function PreferencesTab() {
  const themeCtx = useThemeMode()
  const toast = useToast()
  const [theme, setTheme] = useState<'light' | 'dark' | 'system'>(themeCtx.mode)
  const [language, setLanguage] = useState('en')
  const [timezone, setTimezone] = useState('Asia/Bangkok')
  const [dateFormat, setDateFormat] = useState('MM/DD/YYYY')
  const [itemsPerPage, setItemsPerPage] = useState(10)
  const [saving, setSaving] = useState(false)

  const handleThemeChange = (newTheme: 'light' | 'dark' | 'system') => {
    setTheme(newTheme)
    if (newTheme !== 'system') {
      themeCtx.setMode(newTheme)
    } else {
      const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches
      themeCtx.setMode(prefersDark ? 'dark' : 'light')
    }
  }

  const handleSave = async () => {
    setSaving(true)
    try {
      localStorage.setItem('preferences', JSON.stringify({ theme, language, timezone, dateFormat, itemsPerPage }))
      toast.success('Preferences saved successfully')
    } catch {
      toast.error('Failed to save preferences')
    } finally {
      setSaving(false)
    }
  }

  const timezones = [
    'Asia/Bangkok', 'Asia/Ho_Chi_Minh', 'Asia/Jakarta', 'Asia/Manila',
    'Asia/Singapore', 'Asia/Tokyo', 'Asia/Shanghai', 'Asia/Kolkata',
    'America/New_York', 'America/Chicago', 'America/Denver', 'America/Los_Angeles',
    'Europe/London', 'Europe/Paris', 'Europe/Berlin',
    'Australia/Sydney', 'Pacific/Auckland',
    'UTC',
  ]

  return (
    <Box>
      <SettingsCard title="Appearance" description="Customize how the application looks.">
        <Box sx={{ mb: 3 }}>
          <Typography variant="body2" fontWeight="medium" gutterBottom>
            Theme
          </Typography>
          <Box sx={{ display: 'flex', gap: 2, flexWrap: 'wrap' }}>
            {(['light', 'dark', 'system'] as const).map((t) => (
              <Button
                key={t}
                variant={theme === t ? 'contained' : 'outlined'}
                onClick={() => handleThemeChange(t)}
                sx={{ textTransform: 'capitalize', minWidth: 120 }}
              >
                {t === 'light' && <PaletteIcon sx={{ mr: 1 }} />}
                {t === 'dark' && <PaletteIcon sx={{ mr: 1 }} />}
                {t === 'system' && <LaptopIcon sx={{ mr: 1 }} />}
                {t.charAt(0).toUpperCase() + t.slice(1)}
              </Button>
            ))}
          </Box>
        </Box>
      </SettingsCard>

      <SettingsCard title="Regional Settings" description="Configure language, timezone, and date preferences.">
        <Grid container spacing={3}>
          <Grid item xs={12} sm={6}>
            <FormControl fullWidth>
              <InputLabel id="language-label">Language</InputLabel>
              <Select
                labelId="language-label"
                value={language}
                label="Language"
                onChange={(e) => setLanguage(e.target.value)}
                startAdornment={<LanguageIcon sx={{ mr: 1, color: 'text.secondary' }} />}
              >
                <MenuItem value="en">English</MenuItem>
                <MenuItem value="th">Thai (<span lang="th">ภาษาไทย</span>)</MenuItem>
                <MenuItem value="ja">Japanese (日本語)</MenuItem>
                <MenuItem value="zh">Chinese (中文)</MenuItem>
                <MenuItem value="vi">Vietnamese (Tiếng Việt)</MenuItem>
              </Select>
            </FormControl>
          </Grid>
          <Grid item xs={12} sm={6}>
            <FormControl fullWidth>
              <InputLabel id="timezone-label">Timezone</InputLabel>
              <Select
                labelId="timezone-label"
                value={timezone}
                label="Timezone"
                onChange={(e) => setTimezone(e.target.value)}
                startAdornment={<AccessTimeIcon sx={{ mr: 1, color: 'text.secondary' }} />}
              >
                {timezones.map((tz) => (
                  <MenuItem key={tz} value={tz}>
                    {tz.replace('_', ' ')}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>
          </Grid>
          <Grid item xs={12} sm={6}>
            <FormControl fullWidth>
              <InputLabel id="date-format-label">Date Format</InputLabel>
              <Select
                labelId="date-format-label"
                value={dateFormat}
                label="Date Format"
                onChange={(e) => setDateFormat(e.target.value)}
                startAdornment={<CalendarIcon sx={{ mr: 1, color: 'text.secondary' }} />}
              >
                <MenuItem value="MM/DD/YYYY">MM/DD/YYYY</MenuItem>
                <MenuItem value="DD/MM/YYYY">DD/MM/YYYY</MenuItem>
                <MenuItem value="YYYY-MM-DD">YYYY-MM-DD</MenuItem>
              </Select>
            </FormControl>
          </Grid>
          <Grid item xs={12} sm={6}>
            <FormControl fullWidth>
              <InputLabel id="ipp-label">Items per Page</InputLabel>
              <Select
                labelId="ipp-label"
                value={itemsPerPage}
                label="Items per Page"
                onChange={(e) => setItemsPerPage(Number(e.target.value))}
                startAdornment={<ListAltIcon sx={{ mr: 1, color: 'text.secondary' }} />}
              >
                <MenuItem value={10}>10</MenuItem>
                <MenuItem value={25}>25</MenuItem>
                <MenuItem value={50}>50</MenuItem>
                <MenuItem value={100}>100</MenuItem>
              </Select>
            </FormControl>
          </Grid>
        </Grid>
        <Box sx={{ mt: 3, display: 'flex', justifyContent: 'flex-end' }}>
          <Button
            variant="contained"
            startIcon={saving ? <CircularProgress size={20} color="inherit" /> : <SaveIcon />}
            onClick={handleSave}
            disabled={saving}
          >
            {saving ? 'Saving...' : 'Save Preferences'}
          </Button>
        </Box>
      </SettingsCard>
    </Box>
  )
}

// ============================================================
// Tab 4: Notifications
// ============================================================
function NotificationsTab() {
  const toast = useToast()
  const [emailNotifs, setEmailNotifs] = useState({
    campaignStatus: true,
    budgetAlerts: true,
    approvalRequests: true,
    weeklyReports: false,
  })
  const [pushNotifs, setPushNotifs] = useState({
    campaignStatus: true,
    budgetAlerts: false,
    approvalRequests: true,
    weeklyReports: false,
  })
  const [saving, setSaving] = useState(false)

  const handleEmailToggle = (key: keyof typeof emailNotifs) => {
    setEmailNotifs((prev) => ({ ...prev, [key]: !prev[key] }))
  }

  const handlePushToggle = (key: keyof typeof pushNotifs) => {
    setPushNotifs((prev) => ({ ...prev, [key]: !prev[key] }))
  }

  const handleSave = async () => {
    setSaving(true)
    try {
      localStorage.setItem('notificationPreferences', JSON.stringify({ email: emailNotifs, push: pushNotifs }))
      toast.success('Notification preferences saved')
    } catch {
      toast.error('Failed to save notification preferences')
    } finally {
      setSaving(false)
    }
  }

  const notifItems = [
    {
      key: 'campaignStatus' as const,
      title: 'Campaign Status Changes',
      description: 'Get notified when campaigns are paused, activated, or completed',
    },
    {
      key: 'budgetAlerts' as const,
      title: 'Budget Alerts',
      description: 'Receive alerts when campaign budgets reach critical thresholds',
    },
    {
      key: 'approvalRequests' as const,
      title: 'Approval Requests',
      description: 'Notifications for pending approvals and approval outcomes',
    },
    {
      key: 'weeklyReports' as const,
      title: 'Weekly Reports',
      description: 'Receive a weekly summary of campaign performance',
    },
  ]

  return (
    <Box>
      <SettingsCard title="Notification Channels" description="Choose how you want to receive notifications.">
        {/* Email Notifications */}
        <Box sx={{ mb: 4 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 2 }}>
            <Typography variant="subtitle1" fontWeight="bold">
              Email Notifications
            </Typography>
            <Chip label="Email" size="small" color="primary" variant="outlined" />
          </Box>
          <Grid container spacing={2}>
            {notifItems.map((item) => (
              <Grid item xs={12} key={item.key}>
                <Box
                  sx={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    p: 2,
                    borderRadius: 2,
                    bgcolor: 'grey.50',
                  }}
                >
                  <Box>
                    <Typography variant="body2" fontWeight="medium">
                      {item.title}
                    </Typography>
                    <Typography variant="caption" color="text.secondary">
                      {item.description}
                    </Typography>
                  </Box>
                  <Switch
                    checked={emailNotifs[item.key]}
                    onChange={() => handleEmailToggle(item.key)}
                  />
                </Box>
              </Grid>
            ))}
          </Grid>
        </Box>

        <Divider sx={{ my: 3 }} />

        {/* Push Notifications */}
        <Box sx={{ mb: 3 }}>
          <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, mb: 2 }}>
            <Typography variant="subtitle1" fontWeight="bold">
              Push Notifications
            </Typography>
            <Chip label="Push" size="small" color="secondary" variant="outlined" />
          </Box>
          <Grid container spacing={2}>
            {notifItems.map((item) => (
              <Grid item xs={12} key={item.key}>
                <Box
                  sx={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    p: 2,
                    borderRadius: 2,
                    bgcolor: 'grey.50',
                  }}
                >
                  <Box>
                    <Typography variant="body2" fontWeight="medium">
                      {item.title}
                    </Typography>
                    <Typography variant="caption" color="text.secondary">
                      {item.description}
                    </Typography>
                  </Box>
                  <Switch
                    checked={pushNotifs[item.key]}
                    onChange={() => handlePushToggle(item.key)}
                  />
                </Box>
              </Grid>
            ))}
          </Grid>
        </Box>

        <Box sx={{ display: 'flex', justifyContent: 'flex-end', mt: 2 }}>
          <Button
            variant="contained"
            startIcon={saving ? <CircularProgress size={20} color="inherit" /> : <SaveIcon />}
            onClick={handleSave}
            disabled={saving}
          >
            {saving ? 'Saving...' : 'Save Notification Settings'}
          </Button>
        </Box>
      </SettingsCard>
    </Box>
  )
}

// ============================================================
// Tab 5: Integrations
// ============================================================
function IntegrationsTab() {
  return (
    <Box>
      <SettingsCard title="Integrations" description="Connect and manage your platforms on the integrations page.">
        <Button variant="contained" component={Link} href="/integrations" endIcon={<OpenInNewIcon />}>
          Open integrations
        </Button>
      </SettingsCard>
    </Box>
  )
}

// ============================================================
// Main Settings Page
// ============================================================
export default function SettingsPage() {
  const [activeTab, setActiveTab] = useState(0)
  const [snackbar, setSnackbar] = useState<{ open: boolean; message: string; severity: 'success' | 'error' | 'info' | 'warning' }>({
    open: false,
    message: '',
    severity: 'info',
  })

  const handleTabChange = (_event: React.SyntheticEvent, newValue: number) => {
    setActiveTab(newValue)
  }

  const handleCloseSnackbar = () => {
    setSnackbar((prev) => ({ ...prev, open: false }))
  }

  return (
    <Box>
      {/* Page Header */}
      <Box sx={{ mb: 4 }}>
        <Typography variant="h4" fontWeight="bold" gutterBottom>
          Settings
        </Typography>
        <Typography variant="body2" color="text.secondary">
          Manage your account settings, preferences, and integrations.
        </Typography>
      </Box>

      {/* Tabs Navigation */}
      <Card sx={{ mb: 3 }}>
        <Box sx={{ borderBottom: 1, borderColor: 'divider' }}>
          <Tabs
            value={activeTab}
            onChange={handleTabChange}
            variant="scrollable"
            scrollButtons="auto"
            aria-label="Settings tabs"
            sx={{
              '& .MuiTab-root': {
                minHeight: 56,
                fontWeight: 500,
                textTransform: 'none',
              },
            }}
          >
            {settingTabs.map((tab) => (
              <Tab
                key={tab.value}
                label={tab.label}
                icon={tab.icon}
                iconPosition="start"
                id={`settings-tab-${tab.value}`}
                aria-controls={`settings-tabpanel-${tab.value}`}
              />
            ))}
          </Tabs>
        </Box>
      </Card>

      {/* Tab Content */}
      <Box sx={{ mt: 2 }}>
        <TabPanel value={activeTab} index={0} id="settings-tabpanel-0">
          <ProfileTab />
        </TabPanel>
        <TabPanel value={activeTab} index={1} id="settings-tabpanel-1">
          <SecurityTab />
        </TabPanel>
        <TabPanel value={activeTab} index={2} id="settings-tabpanel-2">
          <PreferencesTab />
        </TabPanel>
        <TabPanel value={activeTab} index={3} id="settings-tabpanel-3">
          <NotificationsTab />
        </TabPanel>
        <TabPanel value={activeTab} index={4} id="settings-tabpanel-4">
          <IntegrationsTab />
        </TabPanel>
      </Box>

      {/* Snackbar for general feedback */}
      <Snackbar
        open={snackbar.open}
        autoHideDuration={4000}
        onClose={handleCloseSnackbar}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
      >
        <Alert onClose={handleCloseSnackbar} severity={snackbar.severity} sx={{ width: '100%' }}>
          {snackbar.message}
        </Alert>
      </Snackbar>
    </Box>
  )
}
