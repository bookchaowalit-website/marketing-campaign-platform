'use client'

import { useState, useRef, useCallback } from 'react'
import { useRouter } from 'next/navigation'
import {
  Alert,
  IconButton,
  Badge,
  Popover,
  Box,
  Typography,
  List,
  ListItem,
  ListItemAvatar,
  ListItemText,
  ListItemButton,
  Avatar,
  Button,
  Divider,
  Chip,
  Skeleton,
} from '@mui/material'
import NotificationsNoneIcon from '@mui/icons-material/NotificationsNone'
import InfoIcon from '@mui/icons-material/Info'
import CheckCircleIcon from '@mui/icons-material/CheckCircle'
import WarningIcon from '@mui/icons-material/Warning'
import ErrorIcon from '@mui/icons-material/Error'
import { useNotifications } from '@/hooks/useNotifications'
import { notificationSeverity, relativeTime, type Notification } from '@/lib/notifications'

const typeConfig: Record<ReturnType<typeof notificationSeverity>, { color: string; bg: string; icon: React.ReactNode }> = {
  info: {
    color: '#1976d2',
    bg: '#e3f2fd',
    icon: <InfoIcon fontSize="small" />,
  },
  success: {
    color: '#2e7d32',
    bg: '#e8f5e9',
    icon: <CheckCircleIcon fontSize="small" />,
  },
  warning: {
    color: '#ed6c02',
    bg: '#fff3e0',
    icon: <WarningIcon fontSize="small" />,
  },
  error: {
    color: '#d32f2f',
    bg: '#ffebee',
    icon: <ErrorIcon fontSize="small" />,
  },
}

function NotificationItem({
  notification,
  onMarkRead,
  onClose,
}: {
  notification: Notification
  onMarkRead: (id: string) => void
  onClose: () => void
}) {
  const router = useRouter()
  const config = typeConfig[notificationSeverity(notification.type)]

  const handleClick = () => {
    if (!notification.read_at) onMarkRead(notification.id)
    router.push(notification.link)
    onClose()
  }

  return (
    <ListItem
      disablePadding
      sx={{
        bgcolor: notification.read_at ? 'transparent' : 'action.hover',
        borderBottom: '1px solid',
        borderColor: 'divider',
      }}
    >
      <ListItemButton onClick={handleClick}>
        <ListItemAvatar>
          <Avatar
            sx={{
              bgcolor: config.bg,
              color: config.color,
              width: 36,
              height: 36,
            }}
          >
            {config.icon}
          </Avatar>
        </ListItemAvatar>
        <ListItemText
          primary={
            <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexWrap: 'wrap' }}>
              <Typography variant="subtitle2" sx={{ fontWeight: notification.read_at ? 400 : 600 }}>
                {notification.title}
              </Typography>
              {!notification.read_at && (
                <Chip
                  label="New"
                  size="small"
                  sx={{
                    height: 18,
                    fontSize: '0.65rem',
                    bgcolor: 'primary.main',
                    color: 'white',
                    fontWeight: 600,
                  }}
                />
              )}
            </Box>
          }
          secondary={
            <>
              <Typography
                variant="body2"
                color="text.secondary"
                sx={{
                  overflow: 'hidden',
                  textOverflow: 'ellipsis',
                  display: '-webkit-box',
                  WebkitLineClamp: 2,
                  WebkitBoxOrient: 'vertical',
                  my: 0.5,
                  wordBreak: 'break-word',
                }}
              >
                {notification.message}
              </Typography>
              <Typography variant="caption" color="text.disabled" sx={{ display: 'block' }}>
                {relativeTime(notification.created_at)}
              </Typography>
            </>
          }
        />
      </ListItemButton>
    </ListItem>
  )
}

export default function NotificationBell() {
  const [anchorEl, setAnchorEl] = useState<HTMLElement | null>(null)
  const anchorRef = useRef<HTMLButtonElement>(null)

  const open = Boolean(anchorEl)
  const { unreadCount, list, markRead } = useNotifications(open)

  const handleOpen = useCallback((event: React.MouseEvent<HTMLButtonElement>) => {
    setAnchorEl(event.currentTarget)
  }, [])

  const handleClose = useCallback(() => {
    setAnchorEl(null)
  }, [])

  return (
    <>
      <IconButton
        ref={anchorRef}
        color="inherit"
        onClick={handleOpen}
        aria-label={unreadCount > 0 ? `Open notifications, ${unreadCount} unread` : 'Open notifications'}
        aria-controls={open ? 'notification-popover' : undefined}
        aria-haspopup="true"
        aria-expanded={open ? 'true' : undefined}
      >
        <Badge badgeContent={unreadCount > 0 ? unreadCount : undefined} color="error">
          <NotificationsNoneIcon />
        </Badge>
      </IconButton>

      <Popover
        id="notification-popover"
        open={open}
        anchorEl={anchorEl}
        onClose={handleClose}
        anchorOrigin={{
          vertical: 'bottom',
          horizontal: 'right',
        }}
        transformOrigin={{
          vertical: 'top',
          horizontal: 'right',
        }}
        PaperProps={{
          sx: {
            width: { xs: 'calc(100vw - 32px)', sm: 400 },
            maxHeight: 'calc(100vh - 120px)',
          },
        }}
      >
        {/* Header */}
        <Box
          sx={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            px: 2,
            py: 1.5,
          }}
        >
          <Typography variant="h6" sx={{ fontSize: '1rem' }}>
            Notifications
          </Typography>
          {unreadCount > 0 && (
            <Button size="small" onClick={() => markRead.mutate(undefined)} disabled={markRead.isPending} sx={{ textTransform: 'none' }}>
              Mark all as read
            </Button>
          )}
        </Box>
        <Divider />

        {/* Notification List */}
        <List
          sx={{
            maxHeight: 360,
            overflow: 'auto',
            p: 0,
          }}
        >
          {list.isError ? (
            <Alert severity="error" sx={{ m: 2 }} action={<Button color="inherit" size="small" onClick={() => list.refetch()}>Try again</Button>}>
              Notifications could not be loaded.
            </Alert>
          ) : !list.data ? (
            <Box sx={{ p: 2 }} aria-label="Loading notifications">
              {[0, 1, 2].map((line) => <Skeleton key={line} height={56} />)}
            </Box>
          ) : list.data.length === 0 ? (
            <Box sx={{ py: 4, textAlign: 'center' }}>
              <NotificationsNoneIcon sx={{ fontSize: 48, color: 'text.disabled', mb: 1 }} />
              <Typography color="text.secondary">No notifications yet</Typography>
            </Box>
          ) : (
            list.data.map((notification) => (
              <NotificationItem
                key={notification.id}
                notification={notification}
                onMarkRead={(id) => markRead.mutate(id)}
                onClose={handleClose}
              />
            ))
          )}
        </List>
      </Popover>
    </>
  )
}
