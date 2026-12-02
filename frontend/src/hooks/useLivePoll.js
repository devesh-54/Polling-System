import { useCallback, useEffect, useRef, useState } from 'react'
import { authApi, getToken, getVoterId, WS_URL } from '../api/client'
import { commentsApi, pollsApi } from '../api/polls'

function upsertCommentSorted(prev, incoming) {
  if (!incoming?.id || prev.items.some((c) => c.id === incoming.id)) {
    return prev
  }
  const items = [...prev.items, incoming].sort(
    (a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime(),
  )
  return { ...prev, items, total: prev.total + 1 }
}

function removeCommentById(prev, cid) {
  if (!cid || !prev.items.some((c) => c.id === cid)) {
    return prev
  }
  return {
    ...prev,
    items: prev.items.filter((c) => c.id !== cid),
    total: Math.max(0, prev.total - 1),
  }
}

export function useLivePoll(pollId) {
  const [data, setData] = useState(null)
  const [commentsState, setCommentsState] = useState({
    items: [],
    total: 0,
    page: 1,
    loading: false,
    loadingMore: false,
  })
  const [loading, setLoading] = useState(true)
  const [notFound, setNotFound] = useState(false)
  const [error, setError] = useState('')
  const [wsStatus, setWsStatus] = useState('connecting') // 'connecting' | 'connected' | 'reconnecting'

  const wsRef = useRef(null)
  const reconnectTimerRef = useRef(null)
  const attemptRef = useRef(0)
  const hasConnectedOnceRef = useRef(false)
  const visibilityRef = useRef('always')
  const cancelledRef = useRef(false)

  const fetchPoll = useCallback(async () => {
    try {
      const res = await pollsApi.get(pollId)
      if (cancelledRef.current) return null
      visibilityRef.current = res.poll?.settings?.results_visibility || 'always'
      setData(res)
      setNotFound(false)
      setError('')
      if (res.poll?.settings?.allow_comments) {
        setCommentsState((prev) => ({ ...prev, loading: true }))
        commentsApi
          .list(pollId, 1, 20)
          .then((cRes) => {
            if (cancelledRef.current) return
            const items = cRes.comments || []
            const total = typeof cRes.total === 'number' ? cRes.total : items.length
            setCommentsState({
              items,
              total,
              page: 1,
              loading: false,
              loadingMore: false,
            })
          })
          .catch(() => {
            if (!cancelledRef.current) {
              setCommentsState((prev) => ({ ...prev, loading: false }))
            }
          })
      }
      return res
    } catch (err) {
      if (cancelledRef.current) return null
      if (err.status === 404) {
        setNotFound(true)
      } else {
        setError(err.message || 'Failed to load poll')
      }
      return null
    } finally {
      if (!cancelledRef.current) {
        setLoading(false)
      }
    }
  }, [pollId])

  const connectWS = useCallback(async () => {
    if (cancelledRef.current) return
    clearTimeout(reconnectTimerRef.current)

    if (wsRef.current) {
      const oldWs = wsRef.current
      wsRef.current = null
      oldWs.onopen = null
      oldWs.onmessage = null
      oldWs.onclose = null
      oldWs.close()
    }

    let ticket = ''
    if (visibilityRef.current === 'owner_only' && getToken()) {
      try {
        const res = await authApi.wsTicket()
        ticket = res.ticket || ''
      } catch {
        // Non-owner or expired token falls back to unauthenticated WS view
      }
    }
    if (cancelledRef.current) return

    const params = new URLSearchParams({ voter_id: getVoterId() })
    if (ticket) params.set('ticket', ticket)

    const ws = new WebSocket(`${WS_URL}/ws/polls/${pollId}?${params.toString()}`)
    wsRef.current = ws

    ws.onopen = () => {
      if (cancelledRef.current || wsRef.current !== ws) {
        ws.close()
        return
      }
      const wasReconnect = hasConnectedOnceRef.current
      hasConnectedOnceRef.current = true
      attemptRef.current = 0
      setWsStatus('connected')
      if (wasReconnect) {
        fetchPoll()
      }
    }

    ws.onmessage = (event) => {
      if (cancelledRef.current) return
      let msg
      try {
        msg = JSON.parse(event.data)
      } catch {
        return
      }

      if (msg.type === 'results' && msg.data) {
        setData((prev) => {
          if (!prev) return prev
          const d = msg.data
          return {
            ...prev,
            closed: typeof d.closed === 'boolean' ? d.closed : prev.closed,
            total_votes: typeof d.total_votes === 'number' ? d.total_votes : prev.total_votes,
            results_hidden:
              typeof d.results_hidden === 'boolean' ? d.results_hidden : prev.results_hidden,
            counts: Array.isArray(d.counts) ? d.counts : prev.counts,
            average: typeof d.average === 'number' ? d.average : prev.average,
          }
        })
      } else if (msg.type === 'closed') {
        setData((prev) => (prev ? { ...prev, closed: true } : prev))
      } else if (msg.type === 'comment' && msg.data) {
        setCommentsState((prev) => upsertCommentSorted(prev, msg.data))
      } else if (msg.type === 'comment_deleted' && msg.data?.id) {
        setCommentsState((prev) => removeCommentById(prev, msg.data.id))
      }
    }

    ws.onclose = () => {
      if (cancelledRef.current || wsRef.current !== ws) return
      setWsStatus('reconnecting')
      const base = Math.min(15000, 1000 * 2 ** attemptRef.current)
      const jitter = Math.random() * 500
      attemptRef.current += 1
      reconnectTimerRef.current = setTimeout(() => {
        connectWS()
      }, base + jitter)
    }
  }, [pollId, fetchPoll])

  useEffect(() => {
    cancelledRef.current = false
    hasConnectedOnceRef.current = false
    attemptRef.current = 0
    setLoading(true)

    fetchPoll().then((res) => {
      if (res && !cancelledRef.current) {
        connectWS()
      }
    })

    return () => {
      cancelledRef.current = true
      clearTimeout(reconnectTimerRef.current)
      if (wsRef.current) {
        const oldWs = wsRef.current
        wsRef.current = null
        oldWs.onopen = null
        oldWs.onmessage = null
        oldWs.onclose = null
        oldWs.close()
      }
    }
  }, [pollId, fetchPoll, connectWS])

  const reconnectAndRefresh = useCallback(async () => {
    await fetchPoll()
    await connectWS()
  }, [fetchPoll, connectWS])

  const addLocalComment = useCallback((comment) => {
    setCommentsState((prev) => upsertCommentSorted(prev, comment))
  }, [])

  const removeLocalComment = useCallback((cid) => {
    setCommentsState((prev) => removeCommentById(prev, cid))
  }, [])

  const loadMoreComments = useCallback(async () => {
    const nextPage = commentsState.page + 1
    setCommentsState((prev) => ({ ...prev, loadingMore: true }))
    try {
      const cRes = await commentsApi.list(pollId, nextPage, 20)
      if (cancelledRef.current) return
      const incoming = cRes.comments || []
      setCommentsState((prev) => {
        const seen = new Set(prev.items.map((c) => c.id))
        const merged = [...prev.items, ...incoming.filter((c) => !seen.has(c.id))]
        return {
          ...prev,
          items: merged,
          total: typeof cRes.total === 'number' ? cRes.total : prev.total,
          page: nextPage,
          loadingMore: false,
        }
      })
    } catch {
      if (!cancelledRef.current) {
        setCommentsState((prev) => ({ ...prev, loadingMore: false }))
      }
    }
  }, [pollId, commentsState.page])

  return {
    data,
    setData,
    comments: commentsState.items,
    commentsTotal: commentsState.total,
    commentsLoading: commentsState.loading,
    loadingMoreComments: commentsState.loadingMore,
    loadMoreComments,
    addLocalComment,
    removeLocalComment,
    loading,
    notFound,
    error,
    wsStatus,
    refresh: fetchPoll,
    reconnectAndRefresh,
  }
}
