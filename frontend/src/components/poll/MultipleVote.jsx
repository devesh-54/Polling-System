import { useEffect, useState } from 'react'
import { useAuth } from '../../hooks/useAuth'

export default function MultipleVote({
  poll,
  initialSelection = [],
  submitting,
  onSubmit,
  onValidityChange,
}) {
  const { isAuthenticated } = useAuth()
  const allowMultiple = Boolean(poll.settings?.allow_multiple)
  const allowOther = Boolean(poll.settings?.allow_other)
  const requireNames = Boolean(poll.settings?.require_names) && !isAuthenticated
  const otherIndex = poll.options?.length ?? 0

  const [selection, setSelection] = useState(initialSelection)
  const [otherText, setOtherText] = useState('')
  const [name, setName] = useState('')

  function toggleOption(idx) {
    if (allowMultiple) {
      setSelection((prev) =>
        prev.includes(idx) ? prev.filter((i) => i !== idx) : [...prev, idx],
      )
    } else {
      setSelection([idx])
    }
  }

  const otherSelected = allowOther && selection.includes(otherIndex)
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
      other_text: otherSelected ? otherText.trim() : undefined,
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

      <div className="vote-options-list" role={allowMultiple ? 'group' : 'radiogroup'}>
        {(poll.options || []).map((opt, idx) => {
          const checked = selection.includes(idx)
          return (
            <label key={idx} className={`vote-option-card ${checked ? 'selected' : ''}`}>
              <input
                type={allowMultiple ? 'checkbox' : 'radio'}
                name="poll-option"
                checked={checked}
                onChange={() => toggleOption(idx)}
              />
              <span className="vote-option-indicator" aria-hidden="true" />
              <span className="vote-option-label">{opt.label}</span>
            </label>
          )
        })}

        {allowOther && (
          <div className={`vote-option-card other-card ${otherSelected ? 'selected' : ''}`}>
            <label className="other-card-top">
              <input
                type={allowMultiple ? 'checkbox' : 'radio'}
                name="poll-option"
                checked={otherSelected}
                onChange={() => toggleOption(otherIndex)}
              />
              <span className="vote-option-indicator" aria-hidden="true" />
              <span className="vote-option-label">Other</span>
            </label>
            {otherSelected && (
              <input
                className="input other-text-input"
                type="text"
                maxLength={200}
                placeholder="Write your answer (optional)..."
                value={otherText}
                onChange={(e) => setOtherText(e.target.value)}
              />
            )}
          </div>
        )}
      </div>
    </form>
  )
}
