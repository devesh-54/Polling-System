import { useEffect, useState } from 'react'
import { useAuth } from '../../hooks/useAuth'

export default function RatingVote({
  poll,
  initialSelection = [],
  submitting,
  onSubmit,
  onValidityChange,
}) {
  const { isAuthenticated } = useAuth()
  const scale = poll.scale === 10 ? 10 : 5
  const requireNames = Boolean(poll.settings?.require_names) && !isAuthenticated

  const [score, setScore] = useState(initialSelection[0] || 0)
  const [name, setName] = useState('')

  const nameValid = !requireNames || (name.trim().length >= 2 && name.trim().length <= 40)
  const valid = score >= 1 && score <= scale && nameValid

  useEffect(() => {
    onValidityChange?.(valid)
  }, [valid, onValidityChange])

  function handleSubmit(e) {
    e.preventDefault()
    if (!valid || submitting) return
    onSubmit({
      selection: [score],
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

      <div className="rating-vote-wrap">
        <div className={`rating-circles scale-${scale}`} role="radiogroup" aria-label="Rating">
          {Array.from({ length: scale }, (_, i) => i + 1).map((n) => (
            <button
              key={n}
              type="button"
              role="radio"
              aria-checked={score === n}
              className={`rating-circle ${score === n ? 'selected' : ''}`}
              onClick={() => setScore(n)}
            >
              {n}
            </button>
          ))}
        </div>

        {(poll.low_label || poll.high_label) && (
          <div className="rating-end-labels">
            <span>{poll.low_label}</span>
            <span>{poll.high_label}</span>
          </div>
        )}
      </div>
    </form>
  )
}
