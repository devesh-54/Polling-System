import { useEffect } from 'react'
import { Link } from 'react-router-dom'
import Header from '../components/Header'

export default function NotFoundPage() {
  useEffect(() => {
    document.title = 'Page not found - LivePoll'
  }, [])

  return (
    <div className="page-wrap">
      <Header />
      <main style={{ maxWidth: 480, margin: '64px auto', padding: '0 16px' }}>
        <div
          style={{
            background: 'var(--bg-surface)',
            border: '1px solid var(--border)',
            borderRadius: 'var(--radius-lg)',
            boxShadow: 'var(--shadow-md)',
            padding: 'var(--card-pad)',
            textAlign: 'center',
          }}
        >
          <div style={{ fontSize: '2.5rem', fontWeight: 800, color: 'var(--accent)', marginBottom: 4 }}>
            404
          </div>
          <h1 style={{ margin: '0 0 8px', fontSize: 'var(--text-xl)', fontWeight: 800 }}>
            Page not found
          </h1>
          <p style={{ margin: '0 0 20px', color: 'var(--text-secondary)', fontSize: 'var(--text-sm)' }}>
            The page you are looking for does not exist or may have been moved.
          </p>
          <Link to="/dashboard" className="btn btn-primary">
            Go to dashboard
          </Link>
        </div>
      </main>
    </div>
  )
}
