import { useEffect, useState } from 'react'
import { Check, Search } from 'lucide-react'
import { imagesApi } from '../../api/polls'
import AnimatedNumber from '../AnimatedNumber'
import { STAGGER_ROW_MS, useBarFillPhase } from '../../styles/motion'

export default function ImageResults({ poll, counts = [], totalVotes = 0, mySelection = [] }) {
  const options = poll.options || []
  const { entered, isUpdated } = useBarFillPhase(options.length)
  const maxCount = Math.max(0, ...counts)
  const [lightbox, setLightbox] = useState(null)

  useEffect(() => {
    if (!lightbox) return
    function onKey(e) {
      if (e.key === 'Escape') setLightbox(null)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [lightbox])

  return (
    <>
      <div
        className={`image-vote-grid results-mode ${
          options.length === 3 || options.length >= 5 ? 'cols-3' : ''
        }`}
      >
        {options.map((opt, idx) => {
          const count = counts[idx] || 0
          const pct = totalVotes > 0 ? Math.round((count / totalVotes) * 100) : 0
          const isLeader = totalVotes > 0 && maxCount > 0 && count === maxCount
          const isMine = mySelection.includes(idx)
          const targetPct = entered ? pct : 0
          const rowDelay = idx * STAGGER_ROW_MS
          const labelText = opt.label || `Option ${idx + 1}`
          const src = imagesApi.url(opt.image_id)

          return (
            <div
              key={idx}
              className={`image-result-card ${isLeader ? 'leader' : ''} ${
                isMine && !isLeader ? 'mine' : ''
              }`}
            >
              <div className="image-circle-wrap">
                <div className="image-circle-frame">
                  <img src={src} alt={labelText} loading="lazy" />
                </div>
                <button
                  type="button"
                  className="image-zoom-btn"
                  aria-label={`View ${labelText} larger`}
                  onClick={() => setLightbox({ src, label: opt.label })}
                >
                  <Search size={14} aria-hidden="true" />
                </button>
                {isMine && (
                  <span className="image-circle-check" title="Your vote" aria-label="Your vote">
                    <Check size={13} strokeWidth={3} aria-hidden="true" />
                  </span>
                )}
              </div>

              <div className="image-circle-label" title={labelText}>
                {labelText}
              </div>

              {isLeader && (
                <div className="image-leader-row">
                  <span className="image-leading-tag">Leading</span>
                </div>
              )}

              <div className="image-caption-row2">
                <span className="image-caption-pct">
                  <AnimatedNumber value={pct} delay={rowDelay} />%
                </span>
                <span className="image-caption-votes">
                  <AnimatedNumber value={count} delay={rowDelay} />{' '}
                  {count === 1 ? 'vote' : 'votes'}
                </span>
              </div>

              <div className="image-share-track">
                <div
                  className={`image-share-fill ${isLeader ? 'leader' : ''} ${
                    isUpdated ? 'is-updated' : ''
                  }`}
                  style={{
                    '--row-index': idx,
                    transform: `translateX(${targetPct - 100}%)`,
                  }}
                />
              </div>
            </div>
          )
        })}
      </div>

      {lightbox && (
        <div
          className="lightbox-backdrop"
          role="dialog"
          aria-modal="true"
          onClick={() => setLightbox(null)}
        >
          <div className="lightbox-content" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              className="lightbox-close"
              aria-label="Close image preview"
              onClick={() => setLightbox(null)}
            >
              ×
            </button>
            <img src={lightbox.src} alt={lightbox.label || 'Poll option'} />
            {lightbox.label && <div className="lightbox-caption">{lightbox.label}</div>}
          </div>
        </div>
      )}
    </>
  )
}
