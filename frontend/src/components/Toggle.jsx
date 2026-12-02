import './Toggle.css'

export default function Toggle({ label, checked, onChange }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      className="toggle-switch-row"
      onClick={() => onChange(!checked)}
    >
      <span className="toggle-switch-label">{label}</span>
      <span className={`toggle-track ${checked ? 'on' : ''}`} aria-hidden="true">
        <span className="toggle-thumb" />
      </span>
    </button>
  )
}
