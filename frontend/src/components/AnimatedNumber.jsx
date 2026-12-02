import { useCallback, useMemo } from 'react'
import { useAnimatedSeries } from '../hooks/useAnimatedSeries'

export default function AnimatedNumber({ value, delay = 0, decimals = 0 }) {
  const targets = useMemo(() => [value], [value])
  const getDelay = useCallback(() => delay, [delay])
  const [animated] = useAnimatedSeries(targets, { getDelay })

  const formatted =
    decimals > 0 ? Number(animated).toFixed(decimals) : String(Math.round(animated))

  return <span>{formatted}</span>
}
