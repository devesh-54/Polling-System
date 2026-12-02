import { useCallback, useEffect, useMemo, useState } from 'react'
import { motion } from 'framer-motion'
import AnimatedNumber from '../AnimatedNumber'
import { useAnimatedSeries } from '../../hooks/useAnimatedSeries'
import { EASE_FILL_CUBIC, prefersReducedMotion, useBarFillPhase } from '../../styles/motion'

// Fritsch-Carlson monotone cubic spline interpolation for SVG path + exact Y evaluation
function computeMonotoneSpline(points) {
  const n = points.length
  if (n === 0) return { d: '', evalY: () => 0 }
  if (n === 1) return { d: `M ${points[0].x} ${points[0].y}`, evalY: () => points[0].y }

  const dx = []
  const dy = []
  const slopes = []
  for (let i = 0; i < n - 1; i++) {
    dx[i] = points[i + 1].x - points[i].x
    dy[i] = points[i + 1].y - points[i].y
    slopes[i] = dx[i] === 0 ? 0 : dy[i] / dx[i]
  }

  const m = new Array(n).fill(0)
  m[0] = slopes[0]
  m[n - 1] = slopes[n - 2]
  for (let i = 1; i < n - 1; i++) {
    if (slopes[i - 1] * slopes[i] <= 0) {
      m[i] = 0
    } else {
      m[i] = (slopes[i - 1] + slopes[i]) / 2
    }
  }

  for (let i = 0; i < n - 1; i++) {
    if (slopes[i] === 0) {
      m[i] = 0
      m[i + 1] = 0
    } else {
      const a = m[i] / slopes[i]
      const b = m[i + 1] / slopes[i]
      const h = Math.hypot(a, b)
      if (h > 3) {
        const t = 3 / h
        m[i] = t * a * slopes[i]
        m[i + 1] = t * b * slopes[i]
      }
    }
  }

  let d = `M ${points[0].x.toFixed(2)} ${points[0].y.toFixed(2)}`
  const segs = []
  for (let i = 0; i < n - 1; i++) {
    const seg = dx[i] / 3
    const cp1x = points[i].x + seg
    const cp1y = points[i].y + m[i] * seg
    const cp2x = points[i + 1].x - seg
    const cp2y = points[i + 1].y - m[i + 1] * seg
    segs.push({ y0: points[i].y, cp1y, cp2y, y1: points[i + 1].y })
    d += ` C ${cp1x.toFixed(2)} ${cp1y.toFixed(2)}, ${cp2x.toFixed(2)} ${cp2y.toFixed(2)}, ${points[i + 1].x.toFixed(2)} ${points[i + 1].y.toFixed(2)}`
  }

  const evalY = (idxFloat) => {
    const lo = Math.min(n - 2, Math.max(0, Math.floor(idxFloat)))
    const t = Math.min(1, Math.max(0, idxFloat - lo))
    const u = 1 - t
    const s = segs[lo]
    return u * u * u * s.y0 + 3 * u * u * t * s.cp1y + 3 * u * t * t * s.cp2y + t * t * t * s.y1
  }

  return { d, evalY }
}

export default function RatingResults({
  poll,
  counts = [],
  mySelection = [],
}) {
  const reduced = prefersReducedMotion()
  const { entered, isUpdated } = useBarFillPhase(1)
  const scale = poll.scale === 10 ? 10 : 5

  const buckets = useMemo(
    () => Array.from({ length: scale }, (_, i) => counts[i] || 0),
    [scale, counts],
  )

  // Derive voters, average, and curve from ONE counts object so they can never disagree
  const derivedTotal = buckets.reduce((sum, c) => sum + c, 0)
  const computedAvg =
    derivedTotal > 0
      ? buckets.reduce((sum, c, i) => sum + (i + 1) * c, 0) / derivedTotal
      : 0

  const svgW = 520
  const svgH = 140
  const padX = 18
  const padTop = 18
  const baseY = 126
  const plotW = svgW - padX * 2
  const plotH = baseY - padTop
  const maxBucket = Math.max(1, ...buckets)

  const targetHeights = useMemo(
    () => buckets.map((c) => (derivedTotal === 0 ? 0 : c / maxBucket)),
    [buckets, derivedTotal, maxBucket],
  )

  const [markerReady, setMarkerReady] = useState(() => reduced && derivedTotal > 0)

  const handleEnterComplete = useCallback(() => {
    setMarkerReady(true)
  }, [])

  // If the poll started empty (0 votes) and receives its first vote live, reveal the marker
  useEffect(() => {
    if (derivedTotal > 0 && isUpdated) {
      setMarkerReady(true)
    }
  }, [derivedTotal, isUpdated])

  const getWaveDelay = useCallback((idx, len) => {
    const center = (len - 1) / 2
    return Math.abs(idx - center) * 40
  }, [])

  const animatedHeights = useAnimatedSeries(targetHeights, {
    getDelay: getWaveDelay,
    onEnterComplete: handleEnterComplete,
  })

  const animatedPoints = animatedHeights.map((h, i) => ({
    x: padX + (i / (scale - 1)) * plotW,
    y: baseY - h * plotH,
  }))

  const { d: linePath } = computeMonotoneSpline(animatedPoints)
  const areaPath =
    animatedPoints.length > 0
      ? `${linePath} L ${animatedPoints[animatedPoints.length - 1].x.toFixed(2)} ${baseY} L ${animatedPoints[0].x.toFixed(2)} ${baseY} Z`
      : ''

  // Final curve coordinates for the average marker
  const finalPoints = targetHeights.map((h, i) => ({
    x: padX + (i / (scale - 1)) * plotW,
    y: baseY - h * plotH,
  }))
  const { evalY: evalFinalY } = computeMonotoneSpline(finalPoints)

  const avgNorm = derivedTotal > 0 ? Math.max(0, Math.min(1, (computedAvg - 1) / (scale - 1))) : 0
  const avgX = padX + avgNorm * plotW
  const avgY = evalFinalY(avgNorm * (scale - 1))
  const trackFillPct = derivedTotal > 0 ? avgNorm * 100 : 0

  return (
    <div className="rating-results">
      <div className="rating-stats-row">
        <div className="rating-stat-box">
          <span className="rating-stat-label">Voters</span>
          <span className="rating-stat-val">
            <AnimatedNumber value={derivedTotal} />
          </span>
        </div>
        <div className="rating-stat-box">
          <span className="rating-stat-label">Average</span>
          <span className="rating-stat-val accent">
            {derivedTotal > 0 ? <AnimatedNumber value={computedAvg} decimals={1} /> : '—'}
            <span className="rating-stat-scale"> / {scale}</span>
          </span>
        </div>
        {mySelection.length > 0 && (
          <span className="your-vote-pill">
            Your vote: {mySelection[0]}/{scale}
          </span>
        )}
      </div>

      {/* Smooth SVG distribution curve */}
      <div className="rating-curve-box">
        <svg viewBox={`0 0 ${svgW} ${svgH}`} className="rating-svg" aria-label="Rating distribution">
          <defs>
            <linearGradient id="ratingAreaGrad" x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor="#F97316" stopOpacity="0.26" />
              <stop offset="100%" stopColor="#F97316" stopOpacity="0.02" />
            </linearGradient>
          </defs>
          <line x1={padX} y1={baseY} x2={svgW - padX} y2={baseY} stroke="#e5e7eb" strokeWidth="1.5" />
          {derivedTotal > 0 && (
            <>
              <path d={areaPath} fill="url(#ratingAreaGrad)" />
              <path
                d={linePath}
                fill="none"
                stroke="#F97316"
                strokeWidth="3"
                strokeLinecap="round"
              />
              {markerReady && (
                <>
                  <motion.line
                    x1={avgX}
                    y1={avgY}
                    x2={avgX}
                    y2={baseY}
                    stroke="#F97316"
                    strokeOpacity="0.45"
                    strokeWidth="1.5"
                    strokeDasharray="4 4"
                    initial={reduced ? false : { opacity: 0, scaleY: 0 }}
                    animate={{ opacity: 1, scaleY: 1, x1: avgX, y1: avgY, x2: avgX }}
                    style={{ transformOrigin: `${avgX}px ${baseY}px` }}
                    transition={
                      reduced
                        ? { duration: 0 }
                        : { duration: 0.2, ease: EASE_FILL_CUBIC }
                    }
                  />
                  <motion.circle
                    cx={avgX}
                    cy={avgY}
                    r="6"
                    fill="#F97316"
                    stroke="#ffffff"
                    strokeWidth="2.5"
                    initial={reduced ? false : { opacity: 0, scale: 0.35 }}
                    animate={{ opacity: 1, scale: 1, cx: avgX, cy: avgY }}
                    style={{ transformOrigin: `${avgX}px ${avgY}px` }}
                    transition={
                      reduced
                        ? { duration: 0 }
                        : { duration: 0.2, ease: [0.34, 1.56, 0.64, 1] }
                    }
                  />
                </>
              )}
            </>
          )}
        </svg>
        {derivedTotal === 0 && <div className="rating-empty-note">No ratings yet</div>}
      </div>

      {/* SEPARATE 1..N scale track 14px below the curve */}
      <div className="rating-track-section">
        <div className="rating-track-bar">
          <div
            className={`rating-track-fill ${isUpdated ? 'is-updated' : ''}`}
            style={{ transform: `translateX(${(entered ? trackFillPct : 0) - 100}%)` }}
          />
        </div>
        <div className="rating-buckets-row">
          {buckets.map((c, i) => (
            <div key={i} className="rating-bucket-col">
              <span className={`rating-bucket-num ${mySelection[0] === i + 1 ? 'mine' : ''}`}>
                {i + 1}
              </span>
              <span className="rating-bucket-count">
                <AnimatedNumber value={c} delay={i * 60} />
              </span>
            </div>
          ))}
        </div>
        {(poll.low_label || poll.high_label) && (
          <div className="rating-end-labels">
            <span>{poll.low_label}</span>
            <span>{poll.high_label}</span>
          </div>
        )}
      </div>
    </div>
  )
}
