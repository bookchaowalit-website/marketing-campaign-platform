'use client'

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useAuth } from '@/hooks/useAuth'
import { useToast } from '@/hooks/useToast'
import { notificationApi } from '@/lib/api-client'

/**
 * The stored notifications of the signed-in person. The number is asked for
 * every minute, the list only while it is open.
 */
export function useNotifications(open: boolean) {
  const { user } = useAuth()
  const queryClient = useQueryClient()
  const toast = useToast()
  const key = ['notifications', user?.id]

  const unread = useQuery({
    queryKey: [...key, 'unread'],
    queryFn: notificationApi.unreadCount,
    enabled: Boolean(user),
    refetchInterval: 60_000,
    staleTime: 30_000,
  })
  const list = useQuery({
    queryKey: [...key, 'list'],
    queryFn: notificationApi.list,
    enabled: Boolean(user) && open,
    staleTime: 0,
  })
  // Without an ID everything is marked.
  const markRead = useMutation({
    mutationFn: (id?: string) => (id ? notificationApi.markRead(id) : notificationApi.markAllRead()),
    onError: () => toast.error('The notification could not be marked as read'),
    onSettled: () => queryClient.invalidateQueries({ queryKey: key }),
  })

  return { unreadCount: unread.data ?? 0, list, markRead }
}
