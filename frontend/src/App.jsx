import { useEffect, useState } from 'react'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { AuthProvider, ProtectedRoute } from './hooks/useAuth'
import AuthPage from './pages/AuthPage'
import CreatePollPage from './pages/CreatePollPage'
import DashboardPage from './pages/DashboardPage'
import PollPage from './pages/PollPage'
import NotFoundPage from './pages/NotFoundPage'

function WakeBanner() {
  const [waking, setWaking] = useState(false)

  useEffect(() => {
    function onWake(e) {
      setWaking(Boolean(e.detail))
    }
    window.addEventListener('livepoll:waking', onWake)
    return () => window.removeEventListener('livepoll:waking', onWake)
  }, [])

  if (!waking) return null
  return (
    <div
      role="status"
      style={{
        backgroundColor: 'var(--accent-soft)',
        borderBottom: '1px solid var(--accent-border)',
        color: 'var(--accent-dark)',
        textAlign: 'center',
        padding: '8px 16px',
        fontSize: '0.875rem',
        fontWeight: 600,
      }}
    >
      Waking up the server, this can take up to a minute...
    </div>
  )
}

export default function App() {
  return (
    <AuthProvider>
      <WakeBanner />
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<Navigate to="/dashboard" replace />} />
          <Route path="/login" element={<AuthPage defaultMode="login" />} />
          <Route path="/signup" element={<AuthPage defaultMode="signup" />} />
          <Route
            path="/dashboard"
            element={
              <ProtectedRoute>
                <DashboardPage />
              </ProtectedRoute>
            }
          />
          <Route
            path="/create"
            element={
              <ProtectedRoute>
                <CreatePollPage />
              </ProtectedRoute>
            }
          />
          <Route path="/poll/:id" element={<PollPage />} />
          <Route path="*" element={<NotFoundPage />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  )
}
