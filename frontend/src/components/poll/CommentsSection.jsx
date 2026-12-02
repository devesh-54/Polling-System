import { useEffect, useRef, useState } from 'react'
import { Send, Trash2 } from 'lucide-react'
import { commentsApi } from '../../api/polls'
import { useAuth } from '../../hooks/useAuth'

const COMMENT_NAME_KEY = 'livepoll_comment_name'
const UNDO_MS = 8000

function formatRelativeTime(iso) {
  const diffSec = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 1000))
  if (diffSec < 45) return 'just now'
  const mins = Math.floor(diffSec / 60)
  if (mins < 60) return `${mins} min ago`
  const hrs = Math.floor(mins / 60)
  if (hrs < 24) return `${hrs} hr ago`
  const days = Math.floor(hrs / 24)
  return `${days}d ago`
}

export default function CommentsSection({
  pollId,
  pollOwnerId,
  comments,
  total,
  loading,
  loadingMore,
  isOwner,
  onAdded,
  onDeleted,
  onLoadMore,
}) {
  const { user, isAuthenticated } = useAuth()
  const [name, setName] = useState(() => localStorage.getItem(COMMENT_NAME_KEY) || '')
  const [text, setText] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [confirmId, setConfirmId] = useState('')
  const [deletingId, setDeletingId] = useState('')
  const [error, setError] = useState('')
  const [toasts, setToasts] = useState([]) // newest on top

  const timersRef = useRef({})

  useEffect(() => {
    const timers = timersRef.current
    return () => {
      Object.values(timers).forEach((t) => clearTimeout(t))
    }
  }, [])

  function dismissToast(key) {
    if (timersRef.current[key]) {
      clearTimeout(timersRef.current[key])
      delete timersRef.current[key]
    }
    setToasts((prev) => prev.filter((t) => t.key !== key))
  }

  function pushToast(toast, durationMs = UNDO_MS) {
    setToasts((prev) => [toast, ...prev])
    timersRef.current[toast.key] = setTimeout(() => {
      dismissToast(toast.key)
    }, durationMs)
  }

  const trimmedText = text.trim()
  const valid = trimmedText.length >= 1 && trimmedText.length <= 300

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    if (!valid) {
      setError('Comment must be 1–300 characters.')
      return
    }
    const payload = { text: trimmedText }
    if (!isAuthenticated) {
      const cleanName = name.trim()
      if (cleanName) {
        localStorage.setItem(COMMENT_NAME_KEY, cleanName)
      } else {
        localStorage.removeItem(COMMENT_NAME_KEY)
      }
      payload.name = cleanName || 'Anonymous'
    }

    setSubmitting(true)
    try {
      const res = await commentsApi.create(pollId, payload)
      setText('')
      if (res.comment) onAdded(res.comment)
    } catch (err) {
      if (err.status === 429) {
        setError('You are posting too quickly. Please wait a moment and try again.')
      } else {
        setError(err.message || 'Could not post comment. Please check your connection.')
      }
    } finally {
      setSubmitting(false)
    }
  }

  async function handleDelete(cid) {
    setDeletingId(cid)
    setError('')
    try {
      await commentsApi.remove(pollId, cid)
      setConfirmId('')
      onDeleted(cid)
      pushToast({
        key: `undo-${cid}-${Date.now()}`,
        commentId: cid,
        message: 'Comment deleted',
        type: 'undo',
      })
    } catch (err) {
      setError(err.message || 'Could not delete comment.')
    } finally {
      setDeletingId('')
    }
  }

  async function handleUndo(toast) {
    dismissToast(toast.key)
    try {
      const res = await commentsApi.restore(pollId, toast.commentId)
      if (res.comment) {
        onAdded(res.comment)
      }
    } catch (err) {
      pushToast(
        {
          key: `err-${Date.now()}`,
          message: err.message || 'Could not restore comment.',
          type: 'error',
        },
        5000,
      )
    }
  }

  return (
    <section className="comments-card" aria-label="Comments">
      <div className="comments-header-row">
        <div className="comments-title-group">
          <h2 className="comments-heading">Comments</h2>
          <span className="comments-count-pill">{total}</span>
        </div>
        {isAuthenticated && user && (
          <div className="commenting-as">
            <span className="commenting-as-dot" aria-hidden="true" />
            Commenting as <strong>{user.name}</strong>
          </div>
        )}
      </div>

      <form className="comment-form" onSubmit={handleSubmit}>
        {error && (
          <div className="inline-error" role="alert">
            {error}
          </div>
        )}
        {!isAuthenticated && (
          <input
            className="input"
            type="text"
            maxLength={40}
            placeholder="Name (default: Anonymous)"
            value={name}
            onChange={(e) => setName(e.target.value)}
            aria-label="Your name"
          />
        )}
        <div className="comment-composer-box">
          <div className="comment-composer-row">
            <span className="comment-composer-avatar" aria-hidden="true">
              {(isAuthenticated && user?.name
                ? user.name
                : name.trim() || 'A'
              )
                .charAt(0)
                .toUpperCase()}
            </span>
            <textarea
              className="input comment-textarea-inner"
              rows={3}
              maxLength={300}
              placeholder="Write a comment..."
              value={text}
              onChange={(e) => setText(e.target.value)}
              aria-label="Comment text"
            />
          </div>
          <div className="comment-composer-footer">
            <span className="comment-char-count">{text.length} / 300</span>
            <button
              type="submit"
              className="btn btn-primary btn-sm comment-post-btn"
              disabled={submitting || !valid}
            >
              <Send size={15} aria-hidden="true" />
              <span>{submitting ? 'Posting...' : 'Post comment'}</span>
            </button>
          </div>
        </div>
      </form>

      {loading ? (
        <p className="comments-empty">Loading comments...</p>
      ) : comments.length === 0 ? (
        <p className="comments-empty">No comments yet. Be the first to share your thoughts.</p>
      ) : (
        <>
          <ul className="comments-list">
            {comments.map((c) => {
              const author = c.name || 'Anonymous'
              const initial = author.charAt(0).toUpperCase()
              return (
                <li key={c.id} className="comment-item">
                  <div className="comment-item-head">
                    <div className="comment-author-wrap">
                      <span className="comment-avatar" aria-hidden="true">
                        {initial}
                      </span>
                      <span className="comment-author">{author}</span>
                      {pollOwnerId && c.user_id && c.user_id === pollOwnerId && (
                        <span className="comment-owner-tag">Owner</span>
                      )}
                    </div>
                    <div className="comment-item-right">
                      <span className="comment-time">{formatRelativeTime(c.created_at)}</span>
                      {isOwner &&
                        (confirmId === c.id ? (
                          <div className="comment-confirm-row">
                            <button
                              type="button"
                              className="btn btn-sm comment-confirm-delete"
                              disabled={deletingId === c.id}
                              onClick={() => handleDelete(c.id)}
                            >
                              {deletingId === c.id ? '...' : 'Delete'}
                            </button>
                            <button
                              type="button"
                              className="btn btn-secondary btn-sm comment-confirm-cancel"
                              onClick={() => setConfirmId('')}
                            >
                              Cancel
                            </button>
                          </div>
                        ) : (
                          <button
                            type="button"
                            className="comment-delete-btn"
                            title="Delete comment"
                            aria-label="Delete comment"
                            onClick={() => setConfirmId(c.id)}
                          >
                            <Trash2 size={18} strokeWidth={2} aria-hidden="true" />
                          </button>
                        ))}
                    </div>
                  </div>
                  <p className="comment-body">{c.text}</p>
                </li>
              )
            })}
          </ul>

          {comments.length < total && (
            <button
              type="button"
              className="btn btn-secondary comments-load-more"
              disabled={loadingMore}
              onClick={onLoadMore}
            >
              {loadingMore ? 'Loading...' : 'Load more'}
            </button>
          )}
        </>
      )}

      {toasts.length > 0 && (
        <div className="toast-stack" aria-live="polite">
          {toasts.map((t) => (
            <div
              key={t.key}
              role="status"
              className={`undo-toast ${t.type === 'error' ? 'error' : ''}`}
            >
              <div className="undo-toast-row">
                <span className="undo-toast-msg">{t.message}</span>
                {t.type === 'undo' && (
                  <button
                    type="button"
                    className="undo-toast-btn"
                    onClick={() => handleUndo(t)}
                  >
                    Undo
                  </button>
                )}
              </div>
              {t.type === 'undo' && (
                <div className="undo-toast-progress">
                  <div className="undo-toast-progress-bar" />
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </section>
  )
}
