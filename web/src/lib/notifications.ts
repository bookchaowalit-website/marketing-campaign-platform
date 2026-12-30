/** What the server stores for one person when a campaign changes its state. */
export interface Notification {
  id: string
  type: 'approval_requested' | 'approved' | 'rejected' | 'sent' | 'failed'
  title: string
  message: string
  link: string
  read_at: string | null
  created_at: string
}

const severities: Record<string, 'info' | 'success' | 'warning' | 'error'> = {
  approval_requested: 'warning', approved: 'success', rejected: 'error', sent: 'success', failed: 'error',
}

export const notificationSeverity = (type: string) => severities[type] ?? 'info'

export function relativeTime(date: string, now = new Date()): string {
  const minutes = Math.floor((now.getTime() - new Date(date).getTime()) / 60_000)
  const ago = (count: number, unit: string) => `${count} ${unit}${count === 1 ? '' : 's'} ago`
  if (minutes < 1) return 'just now'
  if (minutes < 60) return ago(minutes, 'minute')
  if (minutes < 24 * 60) return ago(Math.floor(minutes / 60), 'hour')
  if (minutes < 7 * 24 * 60) return ago(Math.floor(minutes / (24 * 60)), 'day')
  return new Date(date).toLocaleDateString()
}
