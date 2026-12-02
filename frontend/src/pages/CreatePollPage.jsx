import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { ImagePlus } from 'lucide-react'
import Header from '../components/Header'
import Select from '../components/Select'
import Toggle from '../components/Toggle'
import { imagesApi, pollsApi } from '../api/polls'
import { cropSquareAndCompressImage, resizeAndCompressImage } from '../utils/imageResize'
import './CreatePollPage.css'

const POLL_TYPES = [
  { id: 'multiple', title: 'Multiple choice', desc: 'Single or multi-select answers' },
  { id: 'image', title: 'Image poll', desc: 'Visual cards with uploaded images' },
  { id: 'ranking', title: 'Ranking poll', desc: 'Voters drag options into order' },
  { id: 'rating', title: 'Rating scale', desc: '1–5 or 1–10 score distribution' },
]

const EDIT_PERMISSIONS = [
  { value: 'nobody', label: 'Nobody', description: 'Votes are final' },
  { value: 'own', label: 'Voters', description: 'Voters can change their own vote' },
  { value: 'admin', label: 'Owner', description: 'Only the poll owner can remove votes' },
  {
    value: 'admin_own',
    label: 'Owner & voters',
    description: 'Voters can change their own vote and the owner can remove votes',
  },
]

const VISIBILITY_OPTIONS = [
  { value: 'always', label: 'Always visible', description: 'Anyone can see live results' },
  {
    value: 'after_vote',
    label: 'Visible after voting',
    description: 'Voters see results once they submit',
  },
  {
    value: 'owner_only',
    label: 'Owner only',
    description: 'Hidden from voters until the poll closes',
  },
]

function emptyImageSlot() {
  return { label: '', image_id: '', preview: '', progress: 0, uploading: false, error: '' }
}

export default function CreatePollPage() {
  const navigate = useNavigate()

  useEffect(() => {
    document.title = 'Create poll - LivePoll'
  }, [])

  const [type, setType] = useState('multiple')
  const [question, setQuestion] = useState('')
  const [showDesc, setShowDesc] = useState(false)
  const [description, setDescription] = useState('')
  const [coverImage, setCoverImage] = useState({
    image_id: '',
    preview: '',
    progress: 0,
    uploading: false,
    error: '',
  })
  const coverInputRef = useRef(null)

  // Multiple & Ranking options
  const [options, setOptions] = useState(['', ''])
  const [showPaste, setShowPaste] = useState(false)
  const [pasteText, setPasteText] = useState('')
  const [allowOther, setAllowOther] = useState(false)

  // Image poll options
  const [imageOpts, setImageOpts] = useState([emptyImageSlot(), emptyImageSlot()])

  // Rating fields
  const [scale, setScale] = useState(5)
  const [lowLabel, setLowLabel] = useState('')
  const [highLabel, setHighLabel] = useState('')

  // Settings
  const [editPermission, setEditPermission] = useState('nobody')
  const [resultsVisibility, setResultsVisibility] = useState('always')
  const [allowMultiple, setAllowMultiple] = useState(false)
  const [requireNames, setRequireNames] = useState(false)
  const [allowComments, setAllowComments] = useState(false)
  const [useCloseDate, setUseCloseDate] = useState(false)
  const [closesAtLocal, setClosesAtLocal] = useState('')

  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  function handleOptionChange(idx, val) {
    setOptions((prev) => prev.map((o, i) => (i === idx ? val : o)))
  }

  function addOption() {
    if (options.length < 10) setOptions((prev) => [...prev, ''])
  }

  function removeOption(idx) {
    if (options.length > 2) setOptions((prev) => prev.filter((_, i) => i !== idx))
  }

  function applyPastedAnswers() {
    const lines = pasteText
      .split(/\r?\n/)
      .map((l) => l.trim())
      .filter(Boolean)
      .slice(0, 10)
    if (lines.length >= 2) {
      setOptions(lines)
    } else if (lines.length === 1) {
      setOptions([lines[0], ''])
    }
    setPasteText('')
    setShowPaste(false)
  }

  function addImageSlot() {
    if (imageOpts.length < 10) setImageOpts((prev) => [...prev, emptyImageSlot()])
  }

  function removeImageSlot(idx) {
    if (imageOpts.length > 2) {
      setImageOpts((prev) => prev.filter((_, i) => i !== idx))
    }
  }

  async function handleCoverFile(file) {
    if (!file) return
    setCoverImage({ image_id: '', preview: '', progress: 5, uploading: true, error: '' })
    try {
      const compressed = await cropSquareAndCompressImage(file, 512)
      const preview = URL.createObjectURL(compressed)
      const res = await imagesApi.uploadWithProgress(compressed, (pct) => {
        setCoverImage((prev) => ({ ...prev, progress: pct }))
      })
      setCoverImage({
        image_id: res.id,
        preview,
        progress: 100,
        uploading: false,
        error: '',
      })
    } catch (err) {
      setCoverImage({
        image_id: '',
        preview: '',
        progress: 0,
        uploading: false,
        error: err.message || 'Cover image upload failed.',
      })
    } finally {
      if (coverInputRef.current) coverInputRef.current.value = ''
    }
  }

  function removeCoverImage() {
    setCoverImage({ image_id: '', preview: '', progress: 0, uploading: false, error: '' })
    if (coverInputRef.current) coverInputRef.current.value = ''
  }

  async function handleImageFile(idx, file) {
    if (!file) return
    setImageOpts((prev) =>
      prev.map((slot, i) =>
        i === idx ? { ...slot, uploading: true, progress: 5, error: '' } : slot,
      ),
    )
    try {
      const compressed = await resizeAndCompressImage(file)
      const preview = URL.createObjectURL(compressed)
      const res = await imagesApi.uploadWithProgress(compressed, (pct) => {
        setImageOpts((prev) =>
          prev.map((slot, i) => (i === idx ? { ...slot, progress: pct } : slot)),
        )
      })
      setImageOpts((prev) =>
        prev.map((slot, i) =>
          i === idx
            ? {
                ...slot,
                image_id: res.id,
                preview,
                uploading: false,
                progress: 100,
                error: '',
              }
            : slot,
        ),
      )
    } catch (err) {
      setImageOpts((prev) =>
        prev.map((slot, i) =>
          i === idx
            ? { ...slot, uploading: false, progress: 0, error: err.message || 'Upload failed' }
            : slot,
        ),
      )
    }
  }

  function validateAndBuildPayload() {
    if (coverImage.uploading) {
      return { error: 'Please wait for the poll picture upload to finish.' }
    }
    const q = question.trim()
    if (q.length < 5 || q.length > 200) {
      return { error: 'Question must be between 5 and 200 characters.' }
    }
    const desc = description.trim()
    if (desc.length > 500) {
      return { error: 'Description must be 500 characters or fewer.' }
    }

    let payloadOptions = []
    if (type === 'multiple' || type === 'ranking') {
      const cleaned = options.map((o) => o.trim()).filter(Boolean)
      if (cleaned.length < 2 || cleaned.length > 10) {
        return { error: 'Please provide 2 to 10 non-empty answer options.' }
      }
      if (new Set(cleaned).size !== cleaned.length) {
        return { error: 'Answer options must be unique.' }
      }
      payloadOptions = cleaned.map((label) => ({ label }))
    } else if (type === 'image') {
      if (imageOpts.some((s) => s.uploading)) {
        return { error: 'Please wait for all image uploads to finish.' }
      }
      if (imageOpts.length < 2 || imageOpts.length > 10) {
        return { error: 'Image polls require 2 to 10 image options.' }
      }
      const missing = imageOpts.findIndex((s) => !s.image_id)
      if (missing !== -1) {
        return { error: `Please upload an image for option ${missing + 1}.` }
      }
      const labels = imageOpts.map((s, i) => s.label.trim() || `Option ${i + 1}`)
      if (new Set(labels).size !== labels.length) {
        return { error: 'Image option labels must be unique.' }
      }
      payloadOptions = imageOpts.map((s, i) => ({
        label: labels[i],
        image_id: s.image_id,
      }))
    } else if (type === 'rating') {
      if (scale !== 5 && scale !== 10) {
        return { error: 'Rating scale must be 5 or 10.' }
      }
      if (lowLabel.trim().length > 30 || highLabel.trim().length > 30) {
        return { error: 'Rating labels must be 30 characters or fewer.' }
      }
    }

    let closesAtISO = ''
    if (useCloseDate) {
      if (!closesAtLocal) {
        return { error: 'Please select a closing date and time.' }
      }
      const dt = new Date(closesAtLocal)
      if (Number.isNaN(dt.getTime()) || dt.getTime() <= Date.now()) {
        return { error: 'Scheduled close date must be in the future.' }
      }
      closesAtISO = dt.toISOString()
    }

    return {
      payload: {
        type,
        question: q,
        description: desc,
        cover_image_id: coverImage.image_id || undefined,
        options: type === 'rating' ? [] : payloadOptions,
        scale: type === 'rating' ? scale : 0,
        low_label: type === 'rating' ? lowLabel.trim() : '',
        high_label: type === 'rating' ? highLabel.trim() : '',
        settings: {
          allow_multiple: type === 'multiple' && allowMultiple,
          require_names: requireNames,
          allow_other: type === 'multiple' && allowOther,
          edit_permission: editPermission,
          results_visibility: resultsVisibility,
          allow_comments: allowComments,
          closes_at: closesAtISO || undefined,
        },
      },
    }
  }

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    const { payload, error: valErr } = validateAndBuildPayload()
    if (valErr) {
      setError(valErr)
      return
    }

    setSubmitting(true)
    try {
      const res = await pollsApi.create(payload)
      navigate(`/poll/${res.poll.id}`, { replace: true })
    } catch (err) {
      setError(err.message || 'Could not create poll.')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="page-wrap">
      <Header />
      <main className="create-main">
        <div className="create-card">
          <h1 className="create-heading">Create a poll</h1>
          <p className="create-sub">Configure your question, options, and live settings.</p>

          <form className="create-form" onSubmit={handleSubmit} noValidate>
            {error && (
              <div className="inline-error" role="alert">
                {error}
              </div>
            )}

            {/* Question + Description */}
            <section className="create-section">
              <div className="label-row">
                <label className="field-label" htmlFor="poll-question">
                  Poll question
                </label>
                <span className="char-hint">{question.trim().length}/200</span>
              </div>
              <div className="question-input-wrap">
                <input
                  id="poll-question"
                  className="input question-input"
                  type="text"
                  maxLength={200}
                  placeholder="Ask something clear and specific..."
                  value={question}
                  onChange={(e) => setQuestion(e.target.value)}
                />
                <button
                  type="button"
                  className="question-img-btn"
                  aria-label="Add a picture"
                  title="Add a picture (optional)"
                  onClick={() => coverInputRef.current?.click()}
                >
                  <ImagePlus size={18} aria-hidden="true" />
                </button>
                <input
                  ref={coverInputRef}
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  hidden
                  onChange={(e) => handleCoverFile(e.target.files?.[0])}
                />
              </div>
              {(coverImage.uploading || coverImage.preview || coverImage.error) && (
                <div className="cover-preview-row">
                  {coverImage.uploading ? (
                    <div className="cover-uploading-box">
                      <span className="char-hint">Uploading picture ({coverImage.progress}%)...</span>
                      <div className="upload-progress">
                        <div
                          className="upload-progress-bar"
                          style={{ width: `${coverImage.progress}%` }}
                        />
                      </div>
                    </div>
                  ) : coverImage.preview ? (
                    <>
                      <img
                        src={coverImage.preview}
                        alt="Poll cover preview"
                        className="cover-preview-circle"
                      />
                      <div className="cover-preview-actions">
                        <button
                          type="button"
                          className="btn btn-secondary btn-sm"
                          onClick={() => coverInputRef.current?.click()}
                        >
                          Change
                        </button>
                        <button
                          type="button"
                          className="btn btn-secondary btn-sm"
                          onClick={removeCoverImage}
                        >
                          Remove
                        </button>
                      </div>
                    </>
                  ) : null}
                  {coverImage.error && <div className="tile-error">{coverImage.error}</div>}
                </div>
              )}
              {!showDesc ? (
                <button
                  type="button"
                  className="text-link-btn"
                  onClick={() => setShowDesc(true)}
                >
                  + Add description (optional)
                </button>
              ) : (
                <div className="desc-box">
                  <div className="label-row">
                    <label className="field-label" htmlFor="poll-desc">
                      Description
                    </label>
                    <span className="char-hint">{description.trim().length}/500</span>
                  </div>
                  <textarea
                    id="poll-desc"
                    className="input"
                    rows={2}
                    maxLength={500}
                    placeholder="Add context for voters..."
                    value={description}
                    onChange={(e) => setDescription(e.target.value)}
                  />
                </div>
              )}
            </section>

            {/* Poll Type */}
            <section className="create-section">
              <span className="field-label">Poll type</span>
              <div className="type-grid">
                {POLL_TYPES.map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    className={`type-card ${type === t.id ? 'active' : ''}`}
                    onClick={() => {
                      setType(t.id)
                      setError('')
                    }}
                  >
                    <span className="type-title">{t.title}</span>
                    <span className="type-desc">{t.desc}</span>
                  </button>
                ))}
              </div>
            </section>

            {/* Options per type */}
            {(type === 'multiple' || type === 'ranking') && (
              <section className="create-section">
                <div className="label-row">
                  <span className="field-label">Answer options</span>
                  <div className="option-actions">
                    <button
                      type="button"
                      className="text-link-btn"
                      onClick={() => setShowPaste((v) => !v)}
                    >
                      {showPaste ? 'Cancel paste' : 'Paste answers'}
                    </button>
                  </div>
                </div>

                {showPaste && (
                  <div className="paste-box">
                    <textarea
                      className="input"
                      rows={4}
                      placeholder="Paste one option per line (max 10)..."
                      value={pasteText}
                      onChange={(e) => setPasteText(e.target.value)}
                    />
                    <button
                      type="button"
                      className="btn btn-secondary btn-sm"
                      onClick={applyPastedAnswers}
                    >
                      Apply lines
                    </button>
                  </div>
                )}

                <div className="options-list">
                  {options.map((opt, idx) => (
                    <div key={idx} className="option-row">
                      <input
                        className="input"
                        type="text"
                        placeholder={`Option ${idx + 1}`}
                        value={opt}
                        onChange={(e) => handleOptionChange(idx, e.target.value)}
                      />
                      <button
                        type="button"
                        className="remove-btn"
                        aria-label={`Remove option ${idx + 1}`}
                        disabled={options.length <= 2}
                        onClick={() => removeOption(idx)}
                      >
                        ×
                      </button>
                    </div>
                  ))}

                  {type === 'multiple' && allowOther && (
                    <div className="option-row other-preview">
                      <input
                        className="input"
                        type="text"
                        value="Other (participant can enter text)"
                        disabled
                      />
                      <button
                        type="button"
                        className="remove-btn"
                        aria-label="Remove Other option"
                        onClick={() => setAllowOther(false)}
                      >
                        ×
                      </button>
                    </div>
                  )}
                </div>

                <div className="option-footer-btns">
                  <button
                    type="button"
                    className="btn btn-secondary btn-sm"
                    disabled={options.length >= 10}
                    onClick={addOption}
                  >
                    + Add option
                  </button>
                  {type === 'multiple' && !allowOther && (
                    <button
                      type="button"
                      className="btn btn-secondary btn-sm"
                      onClick={() => setAllowOther(true)}
                    >
                      + Add &ldquo;Other&rdquo;
                    </button>
                  )}
                </div>
              </section>
            )}

            {type === 'image' && (
              <section className="create-section">
                <div className="label-row">
                  <span className="field-label">Image options (2–10)</span>
                  <span className="char-hint">Resized to 800px, max 300 KB</span>
                </div>
                <div className="image-upload-grid">
                  {imageOpts.map((slot, idx) => (
                    <div key={idx} className="image-tile">
                      <label className="image-drop">
                        {slot.preview ? (
                          <img src={slot.preview} alt={slot.label || `Option ${idx + 1}`} />
                        ) : (
                          <span className="image-drop-hint">
                            {slot.uploading ? `Uploading ${slot.progress}%` : '+ Upload image'}
                          </span>
                        )}
                        <input
                          type="file"
                          accept="image/png,image/jpeg,image/webp"
                          hidden
                          onChange={(e) => handleImageFile(idx, e.target.files?.[0])}
                        />
                      </label>
                      {slot.uploading && (
                        <div className="upload-progress">
                          <div className="upload-progress-bar" style={{ width: `${slot.progress}%` }} />
                        </div>
                      )}
                      {slot.error && <div className="tile-error">{slot.error}</div>}
                      <div className="image-tile-footer">
                        <input
                          className="input"
                          type="text"
                          placeholder={`Option ${idx + 1} label`}
                          value={slot.label}
                          onChange={(e) =>
                            setImageOpts((prev) =>
                              prev.map((s, i) => (i === idx ? { ...s, label: e.target.value } : s)),
                            )
                          }
                        />
                        {imageOpts.length > 2 && (
                          <button
                            type="button"
                            className="remove-btn"
                            aria-label={`Remove image ${idx + 1}`}
                            onClick={() => removeImageSlot(idx)}
                          >
                            ×
                          </button>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
                <button
                  type="button"
                  className="btn btn-secondary btn-sm"
                  disabled={imageOpts.length >= 10}
                  onClick={addImageSlot}
                >
                  + Add image option
                </button>
              </section>
            )}

            {type === 'rating' && (
              <section className="create-section">
                <span className="field-label">Rating scale</span>
                <div className="rating-config">
                  <div className="scale-pills">
                    {[5, 10].map((s) => (
                      <button
                        key={s}
                        type="button"
                        className={`scale-pill ${scale === s ? 'active' : ''}`}
                        onClick={() => setScale(s)}
                      >
                        1 to {s}
                      </button>
                    ))}
                  </div>
                  <div className="rating-labels-row">
                    <div>
                      <label className="field-label" htmlFor="low-label">
                        Low label (optional)
                      </label>
                      <input
                        id="low-label"
                        className="input"
                        maxLength={30}
                        placeholder="e.g. Poor"
                        value={lowLabel}
                        onChange={(e) => setLowLabel(e.target.value)}
                      />
                    </div>
                    <div>
                      <label className="field-label" htmlFor="high-label">
                        High label (optional)
                      </label>
                      <input
                        id="high-label"
                        className="input"
                        maxLength={30}
                        placeholder="e.g. Amazing"
                        value={highLabel}
                        onChange={(e) => setHighLabel(e.target.value)}
                      />
                    </div>
                  </div>
                </div>
              </section>
            )}

            {/* Compact two-column Settings */}
            <section className="create-section settings-section">
              <span className="field-label">Settings</span>
              <div className="settings-grid">
                <Select
                  label="Edit vote permissions"
                  value={editPermission}
                  onChange={setEditPermission}
                  options={EDIT_PERMISSIONS}
                />

                <Select
                  label="Results visibility"
                  value={resultsVisibility}
                  onChange={setResultsVisibility}
                  options={VISIBILITY_OPTIONS}
                />

                {type === 'multiple' && (
                  <Toggle
                    label="Allow multiple options"
                    checked={allowMultiple}
                    onChange={setAllowMultiple}
                  />
                )}

                <Toggle
                  label="Require participant names"
                  checked={requireNames}
                  onChange={setRequireNames}
                />

                <Toggle
                  label="Allow comments"
                  checked={allowComments}
                  onChange={setAllowComments}
                />

                <Toggle
                  label="Close on a scheduled date"
                  checked={useCloseDate}
                  onChange={setUseCloseDate}
                />
              </div>

              {useCloseDate && (
                <div className="close-date-box">
                  <label className="setting-label" htmlFor="closes-at">
                    Closing date &amp; time
                  </label>
                  <input
                    id="closes-at"
                    className="input date-input"
                    type="datetime-local"
                    value={closesAtLocal}
                    onChange={(e) => setClosesAtLocal(e.target.value)}
                  />
                </div>
              )}
            </section>

            <button className="btn btn-primary create-submit" type="submit" disabled={submitting}>
              {submitting ? 'Creating poll...' : 'Create poll'}
            </button>
          </form>
        </div>
      </main>
    </div>
  )
}
