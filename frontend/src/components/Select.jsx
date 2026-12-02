import { useEffect, useId, useRef, useState } from 'react'
import './Select.css'

export default function Select({ label, value, onChange, options, placeholder = 'Select...' }) {
  const [open, setOpen] = useState(false)
  const [flipUp, setFlipUp] = useState(false)
  const [activeIdx, setActiveIdx] = useState(() =>
    Math.max(0, options.findIndex((o) => o.value === value)),
  )

  const wrapRef = useRef(null)
  const triggerRef = useRef(null)
  const typeBufferRef = useRef('')
  const typeTimerRef = useRef(null)
  const labelId = useId()
  const listboxId = useId()

  const selected = options.find((o) => o.value === value)

  useEffect(() => {
    if (!open) return
    function handleOutside(e) {
      if (wrapRef.current && !wrapRef.current.contains(e.target)) {
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', handleOutside)
    return () => document.removeEventListener('mousedown', handleOutside)
  }, [open])

  function openMenu() {
    if (triggerRef.current) {
      const rect = triggerRef.current.getBoundingClientRect()
      const spaceBelow = window.innerHeight - rect.bottom
      const estimatedHeight = Math.min(280, options.length * 56 + 16)
      setFlipUp(spaceBelow < estimatedHeight && rect.top > estimatedHeight)
    }
    const idx = options.findIndex((o) => o.value === value)
    setActiveIdx(idx >= 0 ? idx : 0)
    setOpen(true)
  }

  function closeAndFocusTrigger() {
    setOpen(false)
    triggerRef.current?.focus()
  }

  function selectOption(opt) {
    onChange(opt.value)
    closeAndFocusTrigger()
  }

  function handleKeyDown(e) {
    if (!open) {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp' || e.key === 'Enter' || e.key === ' ') {
        e.preventDefault()
        openMenu()
      }
      return
    }

    switch (e.key) {
      case 'Escape':
        e.preventDefault()
        closeAndFocusTrigger()
        break
      case 'ArrowDown':
        e.preventDefault()
        setActiveIdx((i) => (i + 1) % options.length)
        break
      case 'ArrowUp':
        e.preventDefault()
        setActiveIdx((i) => (i - 1 + options.length) % options.length)
        break
      case 'Home':
        e.preventDefault()
        setActiveIdx(0)
        break
      case 'End':
        e.preventDefault()
        setActiveIdx(options.length - 1)
        break
      case 'Enter':
      case ' ':
        e.preventDefault()
        if (options[activeIdx]) {
          selectOption(options[activeIdx])
        }
        break
      case 'Tab':
        setOpen(false)
        break
      default:
        if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
          typeBufferRef.current += e.key.toLowerCase()
          clearTimeout(typeTimerRef.current)
          typeTimerRef.current = setTimeout(() => {
            typeBufferRef.current = ''
          }, 500)
          const matchIdx = options.findIndex((o) =>
            o.label.toLowerCase().startsWith(typeBufferRef.current),
          )
          if (matchIdx !== -1) {
            setActiveIdx(matchIdx)
          }
        }
    }
  }

  return (
    <div className="custom-select" ref={wrapRef} onKeyDown={handleKeyDown}>
      {label && (
        <span id={labelId} className="setting-label">
          {label}
        </span>
      )}
      <button
        ref={triggerRef}
        type="button"
        className={`custom-select-trigger ${open ? 'open' : ''}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-labelledby={label ? labelId : undefined}
        aria-controls={open ? listboxId : undefined}
        onClick={() => (open ? setOpen(false) : openMenu())}
      >
        <span className="custom-select-value">{selected ? selected.label : placeholder}</span>
        <svg
          className={`custom-select-chevron ${open ? 'rotated' : ''}`}
          width="16"
          height="16"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2.2"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <polyline points="6 9 12 15 18 9" />
        </svg>
      </button>

      {open && (
        <ul
          id={listboxId}
          role="listbox"
          className={`custom-select-panel ${flipUp ? 'flip-up' : ''}`}
          aria-labelledby={label ? labelId : undefined}
        >
          {options.map((opt, idx) => {
            const isSelected = opt.value === value
            const isActive = idx === activeIdx
            return (
              <li
                key={opt.value}
                role="option"
                aria-selected={isSelected}
                className={`custom-select-option ${isSelected ? 'selected' : ''} ${
                  isActive ? 'active' : ''
                }`}
                onMouseEnter={() => setActiveIdx(idx)}
                onMouseDown={(e) => {
                  e.preventDefault()
                  selectOption(opt)
                }}
              >
                <div className="custom-select-opt-text">
                  <span className="custom-select-opt-title">{opt.label}</span>
                  {opt.description && (
                    <span className="custom-select-opt-desc">{opt.description}</span>
                  )}
                </div>
                {isSelected && (
                  <svg
                    className="custom-select-check"
                    width="16"
                    height="16"
                    viewBox="0 0 24 24"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="2.5"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                  >
                    <polyline points="20 6 9 17 4 12" />
                  </svg>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
