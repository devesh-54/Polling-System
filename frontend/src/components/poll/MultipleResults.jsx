import AnimatedNumber from '../AnimatedNumber'
import { STAGGER_ROW_MS, useBarFillPhase } from '../../styles/motion'

export default function MultipleResults({ poll, counts = [], totalVotes = 0, mySelection = [] }) {
  const labels = (poll.options || []).map((o) => o.label)
  if (poll.settings?.allow_other) {
    labels.push('Other')
  }

  const { entered, isUpdated } = useBarFillPhase(labels.length)
  const maxCount = Math.max(0, ...counts)
  const sumCounts = counts.reduce((acc, c) => acc + c, 0)
  const pctDenom = poll.settings?.allow_multiple ? sumCounts : totalVotes

  // Single "versus" split bar when there are exactly 2 options
  if (labels.length === 2) {
    const c0 = counts[0] || 0
    const c1 = counts[1] || 0
    const total = c0 + c1
    const p0 = total > 0 ? Math.round((c0 / total) * 100) : 50
    const p1 = total > 0 ? 100 - p0 : 50
    const leftLeads = c0 >= c1

    return (
      <div className="versus-wrap">
        <div className="versus-headers">
          <div className="versus-side">
            <span className="versus-label">
              {labels[0]}
              {mySelection.includes(0) && <span className="your-vote-pill">Your vote</span>}
            </span>
            <span className="versus-stat">
              <AnimatedNumber value={c0} /> (<AnimatedNumber value={total > 0 ? p0 : 0} />%)
            </span>
          </div>
          <div className="versus-side right">
            <span className="versus-label">
              {mySelection.includes(1) && <span className="your-vote-pill">Your vote</span>}
              {labels[1]}
            </span>
            <span className="versus-stat">
              <AnimatedNumber value={c1} /> (<AnimatedNumber value={total > 0 ? p1 : 0} />%)
            </span>
          </div>
        </div>

        <div className="versus-bar">
          <div
            className={`versus-fill ${leftLeads && total > 0 ? 'leader' : 'muted'} ${
              isUpdated ? 'is-updated' : ''
            }`}
            style={{ width: `${entered ? p0 : 0}%` }}
          />
          <div
            className={`versus-fill ${!leftLeads && total > 0 ? 'leader' : 'muted'} ${
              isUpdated ? 'is-updated' : ''
            }`}
            style={{ width: `${entered ? p1 : 0}%` }}
          />
        </div>
      </div>
    )
  }

  return (
    <div className="results-bars">
      {labels.map((label, idx) => {
        const count = counts[idx] || 0
        const pct = pctDenom > 0 ? Math.round((count / pctDenom) * 100) : 0
        const isLeader = maxCount > 0 && count === maxCount
        const isMine = mySelection.includes(idx)
        const targetPct = entered ? pct : 0
        const rowDelay = idx * STAGGER_ROW_MS

        return (
          <div key={idx} className={`result-bar-row ${isLeader ? 'leader' : ''}`}>
            <div className="result-bar-track">
              <div
                className={`result-bar-fill ${isLeader ? 'leader' : 'muted'} ${
                  isUpdated ? 'is-updated' : ''
                }`}
                style={{
                  '--row-index': idx,
                  transform: `translateX(${targetPct - 100}%)`,
                }}
              />
              <div className="result-bar-content">
                <span className={`result-bar-label ${isLeader && pct > 35 ? 'on-orange' : ''}`}>
                  {label}
                  {isMine && <span className="your-vote-pill">your vote</span>}
                </span>
                <span className="result-bar-numbers">
                  <span className="result-bar-count">
                    <AnimatedNumber value={count} delay={rowDelay} /> ·
                  </span>{' '}
                  <strong>
                    <AnimatedNumber value={pct} delay={rowDelay} />%
                  </strong>
                </span>
              </div>
            </div>
          </div>
        )
      })}
    </div>
  )
}
