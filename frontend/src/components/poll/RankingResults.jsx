import { motion } from 'framer-motion'
import AnimatedNumber from '../AnimatedNumber'
import { STAGGER_ROW_MS, useBarFillPhase } from '../../styles/motion'

export default function RankingResults({ poll, counts = [], mySelection = [] }) {
  const options = poll.options || []
  const { entered, isUpdated } = useBarFillPhase(options.length)

  const items = options
    .map((opt, idx) => ({
      idx,
      label: opt.label,
      points: counts[idx] || 0,
    }))
    .sort((a, b) => b.points - a.points || a.label.localeCompare(b.label) || a.idx - b.idx)

  const maxPoints = Math.max(0, ...items.map((i) => i.points))

  let currentRank = 1
  const rankedItems = items.map((item, pos) => {
    if (pos > 0 && item.points < items[pos - 1].points) {
      currentRank = pos + 1
    }
    return { ...item, rank: currentRank }
  })

  return (
    <div className="ranking-results">
      <div className="ranking-board">
        {rankedItems.map((item, pos) => {
          const pct = maxPoints > 0 ? Math.round((item.points / maxPoints) * 100) : 0
          const isFirst = item.rank === 1 && item.points > 0
          const tier = item.points > 0 && item.rank <= 3 ? `rank-${item.rank}` : 'rank-other'
          const targetPct = entered ? pct : 0
          const rowDelay = pos * STAGGER_ROW_MS

          return (
            <motion.div
              key={item.idx}
              layout
              transition={{ type: 'spring', stiffness: 260, damping: 26 }}
              className={`ranking-row ${tier}`}
            >
              <div className="ranking-row-head">
                <span className={`podium-badge ${tier}`}>#{item.rank}</span>
                <span className="ranking-row-label">{item.label}</span>
                <span className={`ranking-row-pts ${isFirst ? 'leader' : ''}`}>
                  <AnimatedNumber value={item.points} delay={rowDelay} /> pts
                  {isFirst && <span className="leader-word"> (Leader)</span>}
                </span>
              </div>
              <div className="ranking-bar-track">
                <div
                  className={`ranking-bar-fill ${tier} ${isUpdated ? 'is-updated' : ''}`}
                  style={{
                    '--row-index': pos,
                    transform: `translateX(${targetPct - 100}%)`,
                  }}
                />
              </div>
            </motion.div>
          )
        })}
      </div>

      {mySelection.length > 0 && (
        <div className="your-ranking-box">
          <span className="your-ranking-title">Your submitted ranking:</span>
          <span className="your-ranking-list">
            {mySelection
              .map((optIdx, pos) => `${pos + 1}. ${options[optIdx]?.label || ''}`)
              .join('  •  ')}
          </span>
        </div>
      )}
    </div>
  )
}
