import { useEffect, useRef, useState } from 'react'
import {
  DUR_FILL_ENTER_MS,
  DUR_FILL_UPDATE_MS,
  easeFill,
  prefersReducedMotion,
} from '../styles/motion'

function arraysEqual(a, b) {
  if (!a || !b || a.length !== b.length) return false
  for (let i = 0; i < a.length; i++) {
    if (Math.abs(a[i] - b[i]) > 1e-6) return false
  }
  return true
}

/**
 * Shared hook to interpolate a series of numbers from 0 on first mount
 * (with optional per-item stagger) and from current values on live updates.
 */
export function useAnimatedSeries(
  targets,
  {
    enterDuration = DUR_FILL_ENTER_MS,
    updateDuration = DUR_FILL_UPDATE_MS,
    getDelay,
    onEnterComplete,
  } = {},
) {
  const reduced = prefersReducedMotion()
  const allZero = targets.every((v) => v === 0)

  const [values, setValues] = useState(() =>
    reduced || allZero ? [...targets] : targets.map(() => 0),
  )
  const currentRef = useRef(reduced || allZero ? [...targets] : targets.map(() => 0))
  const prevTargetsRef = useRef(null)
  const hasMountedRef = useRef(false)
  const rafIdRef = useRef(0)
  const onEnterCompleteRef = useRef(onEnterComplete)
  onEnterCompleteRef.current = onEnterComplete

  useEffect(() => {
    return () => {
      cancelAnimationFrame(rafIdRef.current)
      rafIdRef.current = 0
      hasMountedRef.current = false
    }
  }, [])

  useEffect(() => {
    if (reduced) {
      cancelAnimationFrame(rafIdRef.current)
      currentRef.current = [...targets]
      prevTargetsRef.current = [...targets]
      hasMountedRef.current = true
      setValues([...targets])
      onEnterCompleteRef.current?.()
      return
    }

    if (hasMountedRef.current && arraysEqual(prevTargetsRef.current, targets)) {
      return
    }

    cancelAnimationFrame(rafIdRef.current)

    const isFirst = !hasMountedRef.current
    hasMountedRef.current = true
    prevTargetsRef.current = [...targets]

    const starts = isFirst
      ? targets.map(() => 0)
      : targets.map((_, i) => currentRef.current[i] ?? 0)
    const ends = [...targets]

    if (arraysEqual(starts, ends)) {
      currentRef.current = ends
      setValues(ends)
      if (isFirst) onEnterCompleteRef.current?.()
      return
    }

    const delays = ends.map((_, i) => (isFirst && getDelay ? getDelay(i, ends.length) : 0))
    const baseDur = isFirst ? enterDuration : updateDuration
    const startTime = performance.now()

    function tick(now) {
      const elapsed = now - startTime
      let allDone = true
      const next = ends.map((end, i) => {
        const d = delays[i]
        const dur = Math.max(1, baseDur - d)
        const localElapsed = elapsed - d
        if (localElapsed <= 0) {
          allDone = false
          return starts[i]
        }
        const progress = Math.min(1, localElapsed / dur)
        if (progress < 1) allDone = false
        const eased = easeFill(progress)
        return starts[i] + (end - starts[i]) * eased
      })

      currentRef.current = next
      setValues(next)

      if (!allDone) {
        rafIdRef.current = requestAnimationFrame(tick)
      } else {
        rafIdRef.current = 0
        currentRef.current = ends
        setValues(ends)
        if (isFirst) onEnterCompleteRef.current?.()
      }
    }

    rafIdRef.current = requestAnimationFrame(tick)
  }, [targets, enterDuration, updateDuration, getDelay, reduced])

  return values
}
