import React, { useState, useEffect } from 'react'
import { get } from './api/client'
import Login from './components/Login'
import Dashboard from './components/Dashboard'

export default function App() {
  const [user, setUser] = useState(null)
  const [loading, setLoading] = useState(true)

  useEffect(() => {
    get('/auth/me')
      .then((data) => {
        setUser(data)
        setLoading(false)
      })
      .catch(() => {
        // 401 is handled by client.js (redirect), other errors mean not logged in
        setUser(null)
        setLoading(false)
      })
  }, [])

  if (loading) {
    return (
      <div className="min-h-screen bg-gray-50 flex items-center justify-center">
        <div className="flex items-center gap-2 text-gray-500">
          <div className="w-5 h-5 border-2 border-gray-300 border-t-gray-600 rounded-full animate-spin" />
          <span>Loading...</span>
        </div>
      </div>
    )
  }

  if (!user) {
    return <Login />
  }

  return <Dashboard user={user} onLogout={() => setUser(null)} />
}
