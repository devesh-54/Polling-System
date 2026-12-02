import { useEffect, useState } from 'react'
import { Check, Search } from 'lucide-react'
import { imagesApi } from '../../api/polls'
import { useAuth } from '../../hooks/useAuth'

export default function ImageVote({
  poll,
  initialSelection = [],
  submitting,
  onSubmit,
  onValidityChange,
}) {
  const { isAuthenticated } = useAuth()
  const allowMultiple = Boolean(poll.settings?.allow_multiple)
  const requireNames = Boolean(poll.settings?.require_names) && !isAuthenticated

  const [selection, setSelection] = useState(initialSelection)
  const [name, setName] = useState('')
  const [lightbox, setLightbox] = useState(null) // { src, label }

  useEffect(() => {
    if (!lightbox) return
    function onKey(e) {
      if (e.key === 'Escape') setLightbox(null)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [lightbox])

  function toggleOption(idx) {
    if (allowMultiple) {
      setSelection((prev) =>
        prev.includes(idx) ? prev.filter((i) => i !== idx) : [...prev, idx],
      )
    } else {
      setSelection([idx])
    }
  }

  const nameValid = !requireNames || (name.trim().length >= 2 && name.trim().length <= 40)
  const valid = selection.length > 0 && nameValid

  useEffect(() => {
    onValidityChange?.(valid)
  }, [valid, onValidityChange])

  function handleSubmit(e) {
    e.preventDefault()
    if (!valid || submitting) return
    onSubmit({
      selection,
      name: requireNames ? name.trim() : undefined,
    })
  }

  return (
    <form id="poll-vote-form" className="vote-form" onSubmit={handleSubmit}>
      {requireNames && (
        <div className="vote-name-field">
          <label className="field-label" htmlFor="voter-name">
            Your name
          </label>
          <input
            id="voter-name"
            className="input"
            type="text"
            maxLength={40}
            placeholder="Enter your name (2–40 characters)"
            value={name}
            onChange={(e) => setName(e.target.value)}
            required
          />
        </div>
      )}

      <div
        className={`image-vote-grid ${
          (poll.options || []).length === 3 || (poll.options || []).length >= 5 ? 'cols-3' : ''
        }`}
        role={allowMultiple ? 'group' : 'radiogroup'}
      >
        {(poll.options || []).map((opt, idx) => {
          const checked = selection.includes(idx)
          const src = imagesApi.url(opt.image_id)
          const labelText = opt.label || `Option ${idx + 1}`
          return (
            <div
              key={idx}
              role={allowMultiple ? 'checkbox' : 'radio'}
              aria-checked={checked}
              tabIndex={0}
              className={`image-vote-card ${checked ? 'selected' : ''}`}
              onClick={() => toggleOption(idx)}
              onKeyDown={(e) => {
                if (e.key === ' ' || e.key === 'Enter') {
                  e.preventDefault()
                  toggleOption(idx)
                }
              }}
            >
              <div className="image-circle-wrap">
                <div className="image-circle-frame">
                  <img src={src} alt={labelText} loading="lazy" />
                </div>
                <button
                  type="button"
                  className="image-zoom-btn"
                  aria-label={`View ${labelText} larger`}
                  onClick={(e) => {
                    e.stopPropagation()
                    setLightbox({ src, label: opt.label })
                  }}
                >
                  <Search size={14} aria-hidden="true" />
                </button>
                {checked && (
                  <span className="image-circle-check" aria-label="Selected">
                    <Check size={13} strokeWidth={3} aria-hidden="true" />
                  </span>
                )}
              </div>

              <div className="image-circle-label" title={labelText}>
                {labelText}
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
    </form>
  )
}
