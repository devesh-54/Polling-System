import { createContext, useContext, useState } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { authApi, clearAuth, getStoredUser, getToken, setAuth } from '../api/client'

const AuthContext = createContext(null)

export function AuthProvider({ children }) {
  const [token, setTokenState] = useState(() => getToken())
  const [user, setUserState] = useState(() => getStoredUser())

  async function login(email, password) {
    const res = await authApi.login(email, password)
    setAuth(res.token, res.user)
    setTokenState(res.token)
    setUserState(res.user)
    return res.user
  }

  async function signup(name, email, password) {
    const res = await authApi.signup(name, email, password)
    setAuth(res.token, res.user)
    setTokenState(res.token)
    setUserState(res.user)
    return res.user
  }

  function logout() {
    clearAuth()
    setTokenState('')
    setUserState(null)
  }

  return (
    <AuthContext.Provider value={{ token, user, isAuthenticated: Boolean(token), login, signup, logout }}>
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside AuthProvider')
  return ctx
}

export function ProtectedRoute({ children }) {
  const { isAuthenticated } = useAuth()
  const location = useLocation()
  if (!isAuthenticated) {
    return <Navigate to="/login" state={{ from: location }} replace />
  }
  return children
}
