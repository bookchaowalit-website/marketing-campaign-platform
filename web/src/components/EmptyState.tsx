import { Box, Typography, Button, SvgIconTypeMap } from '@mui/material'
import { OverridableComponent } from '@mui/material/OverridableComponent'

interface EmptyStateProps {
  icon: OverridableComponent<SvgIconTypeMap<{}, 'svg'>>
  title: string
  description: string
  actionLabel?: string
  onAction?: () => void
}

export function EmptyState({ icon: Icon, title, description, actionLabel, onAction }: EmptyStateProps) {
  return (
    // In a table wider than the screen, stay whole in the part that shows (see MuiTableContainer in the theme).
    <Box className="empty-state" sx={{ py: 8, textAlign: 'center', position: 'sticky', left: 16, maxWidth: 'calc(100cqw - 32px)' }}>
      <Icon sx={{ fontSize: 64, color: 'text.disabled', mb: 2 }} />
      <Typography variant="h6" color="text.secondary" gutterBottom>
        {title}
      </Typography>
      <Typography variant="body2" color="text.disabled" sx={{ mb: 3 }}>
        {description}
      </Typography>
      {actionLabel && onAction && (
        <Button variant="contained" onClick={onAction}>
          {actionLabel}
        </Button>
      )}
    </Box>
  )
}
