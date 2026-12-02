import { useId } from 'react'

export const LivePollLogo = ({ size = 48, className = '' }) => {
  const uid = useId().replace(/:/g, '')
  const glowId = `liveGlow-${uid}`
  const barId = `barGrad-${uid}`

  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 512 512"
      width={size}
      height={size}
      className={className}
      aria-hidden="true"
    >
      <defs>
        <linearGradient id={glowId} x1="0%" y1="0%" x2="100%" y2="100%">
          <stop offset="0%" stopColor="#FF8A3D" />
          <stop offset="100%" stopColor="#EA580C" />
        </linearGradient>
        <linearGradient id={barId} x1="0%" y1="0%" x2="0%" y2="100%">
          <stop offset="0%" stopColor="#FB923C" />
          <stop offset="100%" stopColor="#F97316" />
        </linearGradient>
      </defs>
      <rect width="512" height="512" rx="112" fill="#FFFFFF" />
      <rect x="2" y="2" width="508" height="508" rx="110" fill="none" stroke="#F1F5F9" strokeWidth="4" />
      <g>
        <rect x="120" y="250" width="48" height="150" rx="24" fill="#FED7AA" />
        <rect x="188" y="180" width="48" height="220" rx="24" fill="#FB923C" />
        <rect x="256" y="110" width="48" height="290" rx="24" fill={`url(#${glowId})`} />
        <rect x="324" y="210" width="48" height="180" rx="24" fill={`url(#${barId})`} />
        <circle cx="280" cy="74" r="16" fill="#EA580C" />
        <circle cx="280" cy="74" r="26" fill="none" stroke="#F97316" strokeWidth="4" strokeOpacity="0.4" />
      </g>
    </svg>
  )
}

export default LivePollLogo
