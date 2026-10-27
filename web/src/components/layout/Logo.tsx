import { Link } from 'react-router'

export function LogoMark({ size = 28 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden>
      <defs>
        <linearGradient id="kleos-g" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="var(--brand-a)" />
          <stop offset="1" stopColor="var(--brand-b)" />
        </linearGradient>
      </defs>
      <rect width="64" height="64" rx="16" fill="var(--surface-3)" />
      <path
        d="M20 14v36M20 33l18-19M26 27l16 23"
        stroke="url(#kleos-g)"
        strokeWidth="7"
        strokeLinecap="round"
        strokeLinejoin="round"
        fill="none"
      />
    </svg>
  )
}

export function Logo({ collapsed }: { collapsed?: boolean }) {
  return (
    <Link to="/" className="flex items-center gap-2.5" aria-label="Kleos Studio home">
      <LogoMark />
      {!collapsed && (
        <span className="text-[15.5px] font-semibold tracking-[-0.01em] text-fg">
          Kleos <span className="brand-text">Studio</span>
        </span>
      )}
    </Link>
  )
}
