import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router-dom'
import { ArrowLeft, Check, Link2, Lock, QrCode } from 'lucide-react'
import { FaFacebookF, FaRedditAlien, FaWhatsapp, FaXTwitter } from 'react-icons/fa6'
import Header from '../components/Header'
import AnimatedNumber from '../components/AnimatedNumber'
import CloseConfirmModal from '../components/CloseConfirmModal'
import ShareModal from '../components/ShareModal'
import MultipleVote from '../components/poll/MultipleVote'
import MultipleResults from '../components/poll/MultipleResults'
import ImageVote from '../components/poll/ImageVote'
import ImageResults from '../components/poll/ImageResults'
import RankingVote from '../components/poll/RankingVote'
import RankingResults from '../components/poll/RankingResults'
import RatingVote from '../components/poll/RatingVote'
import RatingResults from '../components/poll/RatingResults'
import CommentsSection from '../components/poll/CommentsSection'
import { imagesApi, pollsApi } from '../api/polls'
import { useAuth } from '../hooks/useAuth'
import { useLivePoll } from '../hooks/useLivePoll'
import { buildShareUrls } from '../utils/shareLinks'
import './PollPage.css'

function formatCountdown(closesAt) {
  if (!closesAt) return ''
  const diff = new Date(closesAt).getTime() - Date.now()
  if (diff <= 0) return 'Closing...'
  const secs = Math.floor(diff / 1000)
  const days = Math.floor(secs / 86400)
  const hrs = Math.floor((secs % 86400) / 3600)
  const mins = Math.floor((secs % 3600) / 60)
  const remSecs = secs % 60
  if (days > 0) return `${days}d ${hrs}h`
  if (hrs > 0) return `${hrs}h ${mins}m`
  if (mins > 0) return `${mins}m ${remSecs}s`
  return `${remSecs}s`
}

function formatOrdinal(n) {
  const mod100 = n % 100
  if (mod100 >= 11 && mod100 <= 13) return `${n}th`
  switch (n % 10) {
    case 1:
      return `${n}st`
    case 2:
      return `${n}nd`
    case 3:
      return `${n}rd`
    default:
      return `${n}th`
  }
}

function canVoterEdit(poll) {
  const perm = poll?.settings?.edit_permission
  return perm === 'own' || perm === 'admin_own' || perm === 'everybody'
}

export default function PollPage() {
  const { id } = useParams()
  const { user } = useAuth()
  const {
    data,
    loading,
    error,
    notFound,
    wsStatus,
    comments,
    commentsTotal,
    commentsLoading,
    loadingMoreComments,
    reconnectAndRefresh,
    loadMoreComments,
    addLocalComment,
    removeLocalComment,
  } = useLivePoll(id)

  const [isEditing, setIsEditing] = useState(false)
  const [voteValid, setVoteValid] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [actionError, setActionError] = useState('')
  const [showShareModal, setShowShareModal] = useState(false)
  const [showCloseConfirm, setShowCloseConfirm] = useState(false)
  const [closingPoll, setClosingPoll] = useState(false)
  const [countdown, setCountdown] = useState('')
  const [copiedLink, setCopiedLink] = useState(false)
  const [coverLightbox, setCoverLightbox] = useState('')

  const poll = data?.poll
  const closed = Boolean(data?.closed)
  const hasVoted = Boolean(data?.has_voted)
  const isOwner = Boolean(user?.id && poll?.owner_id && user.id === poll.owner_id)
  const closesAt = poll?.settings?.closes_at
  const shareUrl = `${window.location.origin}/poll/${id}`
  const shareUrls = buildShareUrls(shareUrl, poll?.question)

  useEffect(() => {
    if (notFound) {
      document.title = 'Poll not found - LivePoll'
    } else if (poll?.question) {
      document.title = `${poll.question} - LivePoll`
    } else {
      document.title = 'LivePoll'
    }
  }, [poll?.question, notFound])

  useEffect(() => {
    if (!closesAt || closed) {
      setCountdown('')
      return
    }
    setCountdown(formatCountdown(closesAt))
    const timer = setInterval(() => {
      setCountdown(formatCountdown(closesAt))
    }, 1000)
    return () => clearInterval(timer)
  }, [closesAt, closed])

  useEffect(() => {
    if (!coverLightbox) return
    function onKey(e) {
      if (e.key === 'Escape') setCoverLightbox('')
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [coverLightbox])

  function handleCopyShareLink() {
    navigator.clipboard?.writeText(shareUrl)
    setCopiedLink(true)
    setTimeout(() => setCopiedLink(false), 1800)
  }

  async function handleVoteSubmit(payload) {
    setActionError('')
    setSubmitting(true)
    const wasEditing = isEditing

    try {
      if (wasEditing) {
        await pollsApi.changeVote(id, payload)
      } else {
        await pollsApi.vote(id, payload)
      }
      setIsEditing(false)
      await reconnectAndRefresh()
    } catch (err) {
      if (err.status === 409) {
        setIsEditing(false)
        setActionError('You have already voted on this poll.')
        await reconnectAndRefresh()
      } else if (err.status === 403) {
        setActionError(err.message || 'This poll is closed or editing is not allowed.')
        await reconnectAndRefresh()
      } else {
        setActionError(err.message || 'Could not submit vote.')
      }
    } finally {
      setSubmitting(false)
    }
  }

  async function confirmCloseNow() {
    setClosingPoll(true)
    try {
      await pollsApi.close(id)
      setShowCloseConfirm(false)
      await reconnectAndRefresh()
    } catch (err) {
      setActionError(err.message || 'Could not close poll.')
    } finally {
      setClosingPoll(false)
    }
  }

  function renderVoteControl() {
    const common = {
      poll,
      initialSelection: data.my_selection || [],
      submitting,
      onSubmit: handleVoteSubmit,
      onValidityChange: setVoteValid,
    }
    switch (poll.type) {
      case 'multiple':
        return <MultipleVote {...common} />
      case 'image':
        return <ImageVote {...common} />
      case 'ranking':
        return <RankingVote {...common} />
      case 'rating':
        return <RatingVote {...common} />
      default:
        return null
    }
  }

  function renderResultsView() {
    if (data.results_hidden) {
      const msg =
        poll.settings?.results_visibility === 'owner_only'
          ? 'Results are hidden by the poll owner until the poll closes.'
          : 'Results appear after you vote.'
      return (
        <div className="results-hidden-box">
          <p className="results-hidden-text">{msg}</p>
        </div>
      )
    }

    const common = {
      poll,
      counts: data.counts || [],
      totalVotes: data.total_votes || 0,
      mySelection: data.my_selection || [],
    }
    switch (poll.type) {
      case 'multiple':
        return <MultipleResults {...common} />
      case 'image':
        return <ImageResults {...common} />
      case 'ranking':
        return <RankingResults {...common} />
      case 'rating':
        return <RatingResults {...common} />
      default:
        return null
    }
  }

  const showVoting = Boolean(poll && !closed && (!hasVoted || isEditing))
  const canEdit = Boolean(poll && !closed && hasVoted && canVoterEdit(poll))
  const hasCover = Boolean(poll?.cover_image_id)

  const isWideImage =
    poll?.type === 'image' &&
    ((poll.options?.length || 0) === 3 || (poll.options?.length || 0) >= 5)

  return (
    <div className="page-wrap">
      <Header />

      <main className={`poll-main ${isWideImage ? 'poll-wide' : ''}`}>
        {isOwner && (
          <div className="poll-top-bar">
            <Link to="/dashboard" className="poll-back-link">
              <ArrowLeft size={16} aria-hidden="true" />
              <span>Back to My polls</span>
            </Link>
          </div>
        )}

        <div className="poll-layout">
          <div className={`poll-card ${hasCover ? 'has-cover' : ''}`}>
            {loading ? (
              <div className="poll-state-box">Loading poll...</div>
            ) : notFound ? (
              <div className="poll-state-box">
                <h2 className="state-title">Poll not found</h2>
                <p className="state-sub">
                  This poll may have been removed or the link is invalid.
                </p>
              </div>
            ) : error ? (
              <div className="inline-error">{error}</div>
            ) : (
              <>
                {hasCover && (
                  <div className="poll-cover-banner">
                    <div className="poll-cover-circle-1" aria-hidden="true" />
                    <div className="poll-cover-circle-2" aria-hidden="true" />
                    <button
                      type="button"
                      className="poll-cover-avatar-btn"
                      aria-label="View poll picture larger"
                      onClick={() => setCoverLightbox(imagesApi.url(poll.cover_image_id))}
                    >
                      <img src={imagesApi.url(poll.cover_image_id)} alt={poll.question} />
                    </button>
                  </div>
                )}

                <div className={`poll-card-body ${hasCover ? 'with-cover' : ''}`}>
                  {closed && (
                    <div className="final-banner" role="status">
                      Final result — this poll is closed
                    </div>
                  )}

                  {poll.type === 'ranking' && poll.options?.length > 0 && (
                    <div className={`poll-kicker-row ${hasCover ? 'centered' : ''}`}>
                      <span className="poll-borda-hint">
                        Borda count (
                        {poll.options.length === 1
                          ? '1st = 1 pt'
                          : `1st = ${poll.options.length} pts … ${formatOrdinal(poll.options.length)} = 1 pt`}
                        )
                      </span>
                    </div>
                  )}

                  <h1 className={`poll-question ${hasCover ? 'centered' : ''}`}>
                    {poll.question}
                  </h1>
                  {poll.description && (
                    <p className={`poll-description ${hasCover ? 'centered' : ''}`}>
                      {poll.description}
                    </p>
                  )}

                  {actionError && (
                    <div className="inline-error" style={{ marginBottom: 14 }} role="alert">
                      {actionError}
                    </div>
                  )}

                  {showVoting ? renderVoteControl() : renderResultsView()}
                </div>
              </>
            )}
          </div>

          {poll && !loading && !notFound && !error && (
            <aside className="poll-sidebar">
              {(showVoting || canEdit) && (
                <div className="poll-submit-slot">
                  {showVoting ? (
                    <div className="sidebar-submit-group">
                      <button
                        type="submit"
                        form="poll-vote-form"
                        className="btn btn-primary sidebar-full-btn"
                        disabled={!voteValid || submitting}
                      >
                        {submitting
                          ? 'Submitting...'
                          : isEditing
                            ? 'Save vote'
                            : 'Submit your vote'}
                      </button>
                      {isEditing && (
                        <button
                          type="button"
                          className="btn btn-secondary sidebar-full-btn"
                          onClick={() => {
                            setIsEditing(false)
                            setActionError('')
                          }}
                        >
                          Cancel
                        </button>
                      )}
                    </div>
                  ) : (
                    <button
                      type="button"
                      className="btn btn-secondary sidebar-full-btn"
                      onClick={() => {
                        setActionError('')
                        setIsEditing(true)
                      }}
                    >
                      Change my vote
                    </button>
                  )}
                </div>
              )}

              <div className="poll-meta-slot">
                <div className="sidebar-compact-group">
                  <div className="sidebar-card sidebar-stats-card">
                    <div className="sidebar-stats-head">
                      <span className="sidebar-label">Votes</span>
                      {!closed && (
                        <span
                          className={`live-badge ${
                            wsStatus === 'connected' ? 'connected' : 'reconnecting'
                          }`}
                        >
                          <span className="live-dot" />
                          {wsStatus === 'connected' ? 'Live' : 'Reconnecting...'}
                        </span>
                      )}
                    </div>
                    <div className="sidebar-votes-total">
                      <AnimatedNumber value={data.total_votes || 0} />
                    </div>
                    <div className="sidebar-status-line">
                      {closed
                        ? 'Poll closed'
                        : countdown
                          ? `Closes in ${countdown}`
                          : 'Accepting votes'}
                    </div>
                  </div>

                  <div className="sidebar-card sidebar-share-card">
                    <div className="sidebar-label" style={{ marginBottom: 8 }}>
                      Share
                    </div>
                    <div className="sidebar-share-list">
                      <a
                        href={shareUrls.x}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="sidebar-share-row"
                      >
                        <span className="share-row-icon brand-x-bg" aria-hidden="true">
                          <FaXTwitter size={13} />
                        </span>
                        <span>X</span>
                      </a>
                      <a
                        href={shareUrls.facebook}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="sidebar-share-row"
                      >
                        <span className="share-row-icon brand-fb-bg" aria-hidden="true">
                          <FaFacebookF size={13} />
                        </span>
                        <span>Facebook</span>
                      </a>
                      <a
                        href={shareUrls.whatsapp}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="sidebar-share-row"
                      >
                        <span className="share-row-icon brand-wa-bg" aria-hidden="true">
                          <FaWhatsapp size={14} />
                        </span>
                        <span>WhatsApp</span>
                      </a>
                      <a
                        href={shareUrls.reddit}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="sidebar-share-row"
                      >
                        <span className="share-row-icon brand-rd-bg" aria-hidden="true">
                          <FaRedditAlien size={14} />
                        </span>
                        <span>Reddit</span>
                      </a>
                      <button
                        type="button"
                        className="sidebar-share-row"
                        onClick={handleCopyShareLink}
                      >
                        <span className="share-row-icon brand-copy-bg" aria-hidden="true">
                          {copiedLink ? <Check size={13} /> : <Link2 size={13} />}
                        </span>
                        <span>{copiedLink ? 'Copied' : 'Copy link'}</span>
                      </button>
                      <button
                        type="button"
                        className="sidebar-share-row"
                        onClick={() => setShowShareModal(true)}
                      >
                        <span className="share-row-icon brand-qr-bg" aria-hidden="true">
                          <QrCode size={13} />
                        </span>
                        <span>QR code</span>
                      </button>
                    </div>
                  </div>
                </div>

                {!closed && isOwner && (
                  <button
                    type="button"
                    className="btn sidebar-close-btn"
                    disabled={closingPoll}
                    onClick={() => setShowCloseConfirm(true)}
                  >
                    <Lock size={15} aria-hidden="true" />
                    <span>{closingPoll ? 'Closing...' : 'Close poll'}</span>
                  </button>
                )}
              </div>
            </aside>
          )}

          {poll?.settings?.allow_comments && (
            <div className="poll-comments-slot">
              <CommentsSection
                pollId={id}
                pollOwnerId={poll.owner_id}
                comments={comments}
                total={commentsTotal}
                loading={commentsLoading}
                loadingMore={loadingMoreComments}
                isOwner={isOwner}
                onAdded={addLocalComment}
                onDeleted={removeLocalComment}
                onLoadMore={loadMoreComments}
              />
            </div>
          )}
        </div>
      </main>

      {coverLightbox && (
        <div
          className="lightbox-backdrop"
          role="dialog"
          aria-modal="true"
          onClick={() => setCoverLightbox('')}
        >
          <div className="lightbox-content" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              className="lightbox-close"
              aria-label="Close poll picture preview"
              onClick={() => setCoverLightbox('')}
            >
              ×
            </button>
            <img src={coverLightbox} alt={poll?.question || 'Poll picture'} />
          </div>
        </div>
      )}

      <CloseConfirmModal
        poll={showCloseConfirm ? poll : null}
        closing={closingPoll}
        onConfirm={confirmCloseNow}
        onCancel={() => setShowCloseConfirm(false)}
      />

      <ShareModal
        open={showShareModal}
        onClose={() => setShowShareModal(false)}
        url={shareUrl}
        question={poll?.question}
        closed={closed}
      />
    </div>
  )
}
