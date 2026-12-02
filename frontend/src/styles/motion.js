import { useEffect, useRef, useState } from 'react'

export const EASE_FILL_CUBIC = [0.22, 1, 0.36, 1]
export const DUR_FILL_ENTER_MS = 900
export const DUR_FILL_UPDATE_MS = 500
export const STAGGER_ROW_MS = 70

export function prefersReducedMotion() {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

/**
 * Evaluates cubic-bezier(0.22, 1, 0.36, 1) at progress t in [0, 1].
 */
export function easeFill(t) {
  if (t <= 0) return 0
  if (t >= 1) return 1
  const [x1, y1, x2, y2] = EASE_FILL_CUBIC
  const cx = 3 * x1
  const bx = 3 * (x2 - x1) - cx
  const ax = 1 - cx - bx

  let u = t
  for (let i = 0; i < 6; i++) {
    const x = ((ax * u + bx) * u + cx) * u - t
    if (Math.abs(x) < 1e-5) break
    const dx = (3 * ax * u + 2 * bx) * u + cx
    if (Math.abs(dx) < 1e-6) break
    u -= x / dx
  }
  u = Math.max(0, Math.min(1, u))

  const cy = 3 * y1
  const by = 3 * (y2 - y1) - cy
  const ay = 1 - cy - by
  return ((ay * u + by) * u + cy) * u
}

/**
 * Tracks first-appearance vs live-update phase for result bars.
 * Double-rAF guarantees the initial 0% frame paints before entering.
 */
export function useBarFillPhase(rowCount = 1) {
  const reduced = prefersReducedMotion()
  const [entered, setEntered] = useState(reduced)
  const [isUpdated, setIsUpdated] = useState(reduced)
  const initialCountRef = useRef(rowCount)

  useEffect(() => {
    if (reduced) {
      setEntered(true)
      setIsUpdated(true)
      return
    }
    let raf1 = 0
    let raf2 = 0
    raf1 = requestAnimationFrame(() => {
      raf2 = requestAnimationFrame(() => {
        setEntered(true)
      })
    })
    const totalEnterMs =
      DUR_FILL_ENTER_MS + Math.max(0, initialCountRef.current - 1) * STAGGER_ROW_MS + 50
    const timerId = setTimeout(() => {
      setIsUpdated(true)
    }, totalEnterMs)

    return () => {
      cancelAnimationFrame(raf1)
      cancelAnimationFrame(raf2)
      clearTimeout(timerId)
    }
  }, [reduced])

  return { entered, isUpdated, reduced }
}
