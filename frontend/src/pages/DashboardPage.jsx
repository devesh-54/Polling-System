import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { Check, Eye, Link2, Lock, Search, Share2 } from 'lucide-react'
import Header from '../components/Header'
import Select from '../components/Select'
import ShareModal from '../components/ShareModal'
import CloseConfirmModal from '../components/CloseConfirmModal'
import { imagesApi, pollsApi } from '../api/polls'
import './DashboardPage.css'

const TYPE_LABELS = {
  multiple: 'Multiple choice',
  image: 'Image poll',
  ranking: 'Ranking',
  rating: 'Rating scale',
}

const TYPE_FILTER_OPTIONS = [
  { value: 'all', label: 'All poll types' },
  { value: 'multiple', label: 'Multiple choice' },
  { value: 'rating', label: 'Rating scale' },
  { value: 'image', label: 'Image poll' },
  { value: 'ranking', label: 'Ranking' },
]

function TypeIcon({ type }) {
  switch (type) {
    case 'image':
      return (
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
          <rect x="3" y="3" width="18" height="18" rx="2" />
          <circle cx="8.5" cy="8.5" r="1.5" />
          <polyline points="21 15 16 10 5 21" />
        </svg>
      )
    case 'ranking':
      return (
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
          <line x1="8" y1="6" x2="21" y2="6" />
          <line x1="8" y1="12" x2="21" y2="12" />
          <line x1="8" y1="18" x2="21" y2="18" />
          <circle cx="4" cy="6" r="1" />
          <circle cx="4" cy="12" r="1" />
          <circle cx="4" cy="18" r="1" />
        </svg>
      )
    case 'rating':
      return (
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
          <polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2" />
        </svg>
      )
    default:
      return (
        <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" aria-hidden="true">
          <circle cx="6" cy="7" r="2" />
          <line x1="11" y1="7" x2="21" y2="7" />
          <circle cx="6" cy="17" r="2" />
          <line x1="11" y1="17" x2="21" y2="17" />
        </svg>
      )
  }
}

export default function DashboardPage() {
  const [polls, setPolls] = useState([])
  const [stats, setStats] = useState({ total_polls: 0, total_votes: 0 })
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [copiedId, setCopiedId] = useState('')
  const [sharePoll, setSharePoll] = useState(null)
  const [closeTarget, setCloseTarget] = useState(null)
  const [closing, setClosing] = useState(false)

  const [query, setQuery] = useState('')
  const [statusFilter, setStatusFilter] = useState('all')
  const [typeFilter, setTypeFilter] = useState('all')

  useEffect(() => {
    document.title = 'My polls - LivePoll'
  }, [])

  useEffect(() => {
    let active = true
    Promise.all([pollsApi.listMine(), pollsApi.stats()])
      .then(([pollsRes, statsRes]) => {
        if (!active) return
        setPolls(pollsRes.polls || [])
        setStats(statsRes)
      })
      .catch((err) => {
        if (active) setError(err.message || 'Failed to load dashboard')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [])

  const activeLiveCount = useMemo(() => polls.filter((p) => !p.closed).length, [polls])

  const filteredPolls = useMemo(() => {
    const q = query.trim().toLowerCase()
    return polls.filter((p) => {
      if (statusFilter === 'live' && p.closed) return false
      if (statusFilter === 'closed' && !p.closed) return false
      if (typeFilter !== 'all' && p.type !== typeFilter) return false
      if (q && !p.question.toLowerCase().includes(q)) return false
      return true
    })
  }, [polls, query, statusFilter, typeFilter])

  function copyLink(id) {
    navigator.clipboard.writeText(`${window.location.origin}/poll/${id}`)
    setCopiedId(id)
    setTimeout(() => setCopiedId(''), 1500)
  }

  async function confirmClosePoll() {
    if (!closeTarget) return
    setClosing(true)
    try {
      await pollsApi.close(closeTarget.id)
      setPolls((prev) =>
        prev.map((p) => (p.id === closeTarget.id ? { ...p, closed: true } : p)),
      )
      setCloseTarget(null)
    } catch (err) {
      setError(err.message || 'Could not close poll.')
      setCloseTarget(null)
    } finally {
      setClosing(false)
    }
  }

  return (
    <div className="page-wrap">
      <Header />
      <main className="dash-main">
        <section className="dash-header-section">
          <div>
            <h1 className="dash-title">My polls</h1>
            <p className="dash-subtitle">Manage, monitor, and share your live audience polls.</p>
          </div>

          <div className="dash-controls-bar">
            <div className="dash-search-wrap">
              <Search size={16} className="dash-search-icon" aria-hidden="true" />
              <input
                type="text"
                className="input dash-search-input"
                placeholder="Search polls..."
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                aria-label="Search polls"
              />
            </div>

            <div className="dash-filters-right">
              <div className="dash-status-pills" role="group" aria-label="Filter by status">
                {['all', 'live', 'closed'].map((s) => (
                  <button
                    key={s}
                    type="button"
                    className={`dash-status-pill ${statusFilter === s ? 'active' : ''}`}
                    onClick={() => setStatusFilter(s)}
                  >
                    {s.charAt(0).toUpperCase() + s.slice(1)}
                  </button>
                ))}
              </div>

              <div className="dash-type-select-wrap">
                <Select
                  value={typeFilter}
                  onChange={setTypeFilter}
                  options={TYPE_FILTER_OPTIONS}
                />
              </div>
            </div>
          </div>
        </section>

        <section className="dash-stats-grid" aria-label="Overview statistics">
          <div className="dash-stat-card">
            <div className="dash-stat-label">TOTAL POLLS</div>
            <div className="dash-stat-bottom">
              <span className="dash-stat-value">{loading ? '—' : stats.total_polls}</span>
              <span className="dash-stat-hint">All time</span>
            </div>
          </div>
          <div className="dash-stat-card">
            <div className="dash-stat-label">TOTAL VOTES</div>
            <div className="dash-stat-bottom">
              <span className="dash-stat-value">{loading ? '—' : stats.total_votes}</span>
              <span className="dash-stat-hint">Across all polls</span>
            </div>
          </div>
          <div className="dash-stat-card">
            <div className="dash-stat-label">ACTIVE LIVE POLLS</div>
            <div className="dash-stat-bottom">
              <span className="dash-stat-value">{loading ? '—' : activeLiveCount}</span>
              <span className="dash-stat-live-hint">
                <span className="dash-live-dot" aria-hidden="true" />
                Accepting votes
              </span>
            </div>
          </div>
        </section>

        {error && <div className="inline-error dash-error">{error}</div>}

        {loading ? (
          <div className="dash-polls-list" aria-label="Loading polls">
            {[1, 2, 3].map((k) => (
              <div key={k} className="dash-skeleton-card">
                <div className="skeleton-line wide" />
                <div className="skeleton-line short" />
              </div>
            ))}
          </div>
        ) : polls.length === 0 ? (
          <div className="dash-empty-card">
            <p className="dash-empty-text">You haven&apos;t created any polls yet.</p>
            <Link to="/create" className="btn btn-primary">
              Create your first poll
            </Link>
          </div>
        ) : filteredPolls.length === 0 ? (
          <div className="dash-empty-card">
            <p className="dash-empty-text">No polls match your current filters.</p>
            <button
              type="button"
              className="btn btn-secondary"
              onClick={() => {
                setQuery('')
                setStatusFilter('all')
                setTypeFilter('all')
              }}
            >
              Clear filters
            </button>
          </div>
        ) : (
          <div className="dash-polls-list">
            {filteredPolls.map((p) => {
              const thumbId = p.cover_image_id || (p.type === 'image' ? p.options?.[0]?.image_id : '')
              return (
                <article key={p.id} className="dash-poll-card">
                  <div className="dash-poll-title-wrap">
                    {thumbId && (
                      <img
                        className="dash-poll-thumb"
                        src={imagesApi.url(thumbId)}
                        alt=""
                        loading="lazy"
                      />
                    )}
                    <h2 className="dash-poll-title">{p.question}</h2>
                  </div>

                  <div className="dash-poll-meta">
                    <span className="dash-type-chip">
                      <TypeIcon type={p.type} />
                      <span>{TYPE_LABELS[p.type] || p.type}</span>
                    </span>
                    <span className="dash-meta-item">
                      {p.total_votes} {p.total_votes === 1 ? 'vote' : 'votes'}
                    </span>
                    {p.type === 'rating' && typeof p.average === 'number' && (
                      <span className="dash-avg-pill">
                        Avg {p.average.toFixed(1)}/{p.scale}
                      </span>
                    )}
                    <span className={`dash-status-badge ${p.closed ? 'closed' : 'live'}`}>
                      {p.closed ? 'Closed' : 'Live'}
                    </span>
                  </div>

                  <div className="dash-poll-actions">
                    <button
                      type="button"
                      className={`icon-action-btn ${copiedId === p.id ? 'copied' : ''}`}
                      title={copiedId === p.id ? 'Copied' : 'Copy link'}
                      aria-label={copiedId === p.id ? 'Copied' : 'Copy link'}
                      onClick={() => copyLink(p.id)}
                    >
                      {copiedId === p.id ? (
                        <Check size={18} strokeWidth={2} aria-hidden="true" />
                      ) : (
                        <Link2 size={18} strokeWidth={2} aria-hidden="true" />
                      )}
                    </button>

                    <button
                      type="button"
                      className="icon-action-btn"
                      title="Share poll"
                      aria-label="Share poll"
                      onClick={() => setSharePoll(p)}
                    >
                      <Share2 size={18} strokeWidth={2} aria-hidden="true" />
                    </button>

                    {!p.closed ? (
                      <button
                        type="button"
                        className="icon-action-btn danger"
                        title="Close poll"
                        aria-label="Close poll"
                        onClick={() => setCloseTarget(p)}
                      >
                        <Lock size={18} strokeWidth={2} aria-hidden="true" />
                      </button>
                    ) : (
                      <span className="dash-action-placeholder" aria-hidden="true" />
                    )}

                    <Link
                      to={`/poll/${p.id}`}
                      className="btn btn-primary dash-view-btn"
                      title="View poll"
                      aria-label="View poll"
                    >
                      <Eye size={18} strokeWidth={2} aria-hidden="true" />
                      <span className="dash-view-label">View</span>
                    </Link>
                  </div>
                </article>
              )
            })}
          </div>
        )}
      </main>

      <ShareModal
        open={Boolean(sharePoll)}
        onClose={() => setSharePoll(null)}
        url={sharePoll ? `${window.location.origin}/poll/${sharePoll.id}` : ''}
        question={sharePoll?.question || ''}
        closed={Boolean(sharePoll?.closed)}
      />

      <CloseConfirmModal
        poll={closeTarget}
        closing={closing}
        onConfirm={confirmClosePoll}
        onCancel={() => setCloseTarget(null)}
      />
    </div>
  )
}
