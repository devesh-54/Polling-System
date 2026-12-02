import { useState, useRef, useEffect } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '../hooks/useAuth'
import { LivePollLogo } from './LivePollLogo'
import './Header.css'

export default function Header() {
  const { user, isAuthenticated, logout } = useAuth()
  const [menuOpen, setMenuOpen] = useState(false)
  const menuRef = useRef(null)
  const navigate = useNavigate()

  useEffect(() => {
    function handleClickOutside(e) {
      if (menuRef.current && !menuRef.current.contains(e.target)) {
        setMenuOpen(false)
      }
    }
    document.addEventListener('mousedown', handleClickOutside)
    return () => document.removeEventListener('mousedown', handleClickOutside)
  }, [])

  function handleLogout() {
    setMenuOpen(false)
    logout()
    navigate('/login')
  }

  return (
    <header className="app-header">
      <div className="app-header-inner">
        <Link to={isAuthenticated ? '/dashboard' : '/login'} className="header-brand">
          <LivePollLogo size={30} />
          <span className="header-brand-text">LivePoll</span>
        </Link>

        {isAuthenticated ? (
          <nav className="header-nav">
            <Link to="/dashboard" className="header-link">
              My polls
            </Link>
            <Link to="/create" className="btn btn-primary header-create-btn">
              + Create poll
            </Link>
            <div className="profile-menu-wrap" ref={menuRef}>
              <button
                type="button"
                className="profile-btn"
                onClick={() => setMenuOpen((v) => !v)}
                aria-expanded={menuOpen}
                aria-haspopup="menu"
              >
                <span className="profile-avatar">
                  {(user?.name || user?.email || 'U').charAt(0).toUpperCase()}
                </span>
              </button>
              {menuOpen && (
                <div className="profile-dropdown" role="menu">
                  <div className="profile-info">
                    <div className="profile-name">{user?.name || 'User'}</div>
                    <div className="profile-email">{user?.email}</div>
                  </div>
                  <button
                    type="button"
                    role="menuitem"
                    className="profile-logout"
                    onClick={handleLogout}
                  >
                    Log out
                  </button>
                </div>
              )}
            </div>
          </nav>
        ) : (
          <nav className="header-nav">
            <Link to="/login" className="btn btn-secondary">
              Log in
            </Link>
          </nav>
        )}
      </div>
    </header>
  )
}
