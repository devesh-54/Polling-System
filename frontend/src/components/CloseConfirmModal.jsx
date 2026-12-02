import { useRef } from 'react'
import { useModalFocus } from '../hooks/useModalFocus'

export default function CloseConfirmModal({ poll, closing, onConfirm, onCancel }) {
  const cardRef = useRef(null)
  useModalFocus(Boolean(poll), cardRef, onCancel)
  if (!poll) return null

  return (
    <div
      className="modal-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label="Close poll"
      onClick={onCancel}
    >
      <div ref={cardRef} className="modal-card" onClick={(e) => e.stopPropagation()}>
        <h2 className="modal-title" style={{ margin: '0 0 8px' }}>
          Close poll now?
        </h2>
        <p
          style={{
            margin: '0 0 20px',
            fontSize: 'var(--text-sm)',
            color: 'var(--text-secondary)',
            overflowWrap: 'anywhere',
          }}
        >
          Voters will no longer be able to submit or change votes on &ldquo;{poll.question}&rdquo;.
        </p>
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: '1fr 1fr',
            gap: 'var(--space-2)',
          }}
        >
          <button type="button" className="btn btn-secondary" onClick={onCancel} disabled={closing}>
            Cancel
          </button>
          <button type="button" className="btn btn-primary" onClick={onConfirm} disabled={closing}>
            {closing ? 'Closing...' : 'Close poll'}
          </button>
        </div>
      </div>
    </div>
  )
}
