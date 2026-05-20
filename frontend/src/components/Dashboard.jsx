import React, { useState, useEffect, useCallback } from 'react'
import {
  GitBranch,
  Zap,
  Activity,
  Settings,
  Menu,
  X,
  LogOut,
  RefreshCw,
  BookOpen,
} from 'lucide-react'
import { Button } from './ui/button'
import { post } from '../api/client'
import RepoTable from './RepoTable'
import ReleaseHistory from './ReleaseHistory'
import ActivityFeed from './ActivityFeed'
import ReleaseNotes from './ReleaseNotes'
import AllReleaseNotes from './AllReleaseNotes'
import { get } from '../api/client'

const NAV_ITEMS = [
  { id: 'releases', label: 'Releases', icon: GitBranch },
  { id: 'history', label: 'Release History', icon: Zap },
  { id: 'notes', label: 'Release Notes', icon: BookOpen },
  { id: 'activity', label: 'Activity', icon: Activity },
  { id: 'settings', label: 'Settings', icon: Settings, disabled: true },
]

export default function Dashboard({ user, onLogout }) {
  const [activeNav, setActiveNav] = useState('releases')
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [repos, setRepos] = useState([])
  const [stages, setStages] = useState([])
  const [reposLoading, setReposLoading] = useState(true)
  const [reposError, setReposError] = useState(null)
  const [lastRefresh, setLastRefresh] = useState(new Date())

  const fetchRepos = useCallback(async () => {
    try {
      const data = await get('/api/repos')
      setRepos(data || [])
      setReposError(null)
    } catch (err) {
      setReposError(err.message)
    } finally {
      setReposLoading(false)
    }
    setLastRefresh(new Date())
  }, [])

  // Optimistically mark a stage as having a newly-created PR so the cell
  // updates instantly without waiting for the next /api/repos response.
  const applyOptimisticPR = useCallback((repoName, stage, prNumber, prUrl) => {
    if (!prNumber || !prUrl) return
    setRepos((prev) =>
      prev.map((repo) => {
        if (repo.name !== repoName) return repo
        const stages = { ...repo.stages }
        if (stages[stage]) {
          stages[stage] = {
            ...stages[stage],
            pr: { number: prNumber, url: prUrl, status: 'open', title: '', author: '', files_changed: 0, additions: 0, deletions: 0 },
          }
        }
        return { ...repo, stages }
      })
    )
  }, [])

  // Fetch stages config once
  useEffect(() => {
    get('/api/config/stages')
      .then((data) => setStages(data || []))
      .catch(() => {})
  }, [])

  // Initial load
  useEffect(() => {
    fetchRepos()
  }, [fetchRepos])

  // Auto-refresh: 10s when any pipeline is active, 30s otherwise
  const hasBuilding = repos.some((repo) =>
    Object.values(repo.stages || {}).some(
      (s) =>
        s.workflow_health?.status === 'in_progress' ||
        s.source_workflow_health?.status === 'in_progress'
    )
  )

  useEffect(() => {
    const interval = setInterval(fetchRepos, hasBuilding ? 10_000 : 30_000)
    return () => clearInterval(interval)
  }, [fetchRepos, hasBuilding])

  // Refresh immediately when the user switches back to this tab (e.g. after
  // merging a PR on GitHub in another tab).
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible') fetchRepos()
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => document.removeEventListener('visibilitychange', onVisible)
  }, [fetchRepos])

  const handleLogout = async () => {
    try {
      await post('/auth/logout')
    } catch {
      // ignore
    }
    onLogout()
  }

  return (
    <div className="min-h-screen bg-gray-50 flex flex-col">
      {/* Header */}
      <header className="bg-white sticky top-0 z-50 border-b border-gray-200 shadow-sm">
        <div className="px-4 py-4 flex items-center justify-between">
          <div className="flex items-center gap-3">
            {/* Mobile hamburger */}
            <button
              className="lg:hidden p-1 rounded-md hover:bg-gray-100"
              onClick={() => setSidebarOpen((v) => !v)}
            >
              {sidebarOpen ? <X className="w-5 h-5" /> : <Menu className="w-5 h-5" />}
            </button>

            <div className="flex items-center gap-2">
              <div className="w-8 h-8 bg-primary rounded-lg flex items-center justify-center">
                <GitBranch className="w-4 h-4 text-primary-foreground" />
              </div>
              <div>
                <h1 className="text-base font-bold text-gray-900 leading-tight">
                  Shipyard
                </h1>
                <p className="text-xs text-gray-500 leading-tight">Release Management</p>
              </div>
            </div>
          </div>

          <div className="flex items-center gap-3">
            <span className="hidden sm:block text-sm text-gray-600">
              {user.name || user.email}
            </span>
            <Button
              variant="ghost"
              size="sm"
              onClick={handleLogout}
              className="flex items-center gap-1.5 text-gray-600 hover:text-gray-900"
            >
              <LogOut className="w-4 h-4" />
              <span className="hidden sm:inline">Logout</span>
            </Button>
          </div>
        </div>
      </header>

      <div className="flex flex-1 overflow-hidden">
        {/* Sidebar overlay (mobile) */}
        {sidebarOpen && (
          <div
            className="fixed inset-0 z-40 bg-black/30 lg:hidden"
            onClick={() => setSidebarOpen(false)}
          />
        )}

        {/* Sidebar */}
        <aside
          className={`
            fixed lg:static inset-y-0 left-0 z-40 w-64 bg-white border-r border-gray-200
            flex flex-col pt-16 lg:pt-0 transition-transform duration-200
            ${sidebarOpen ? 'translate-x-0' : '-translate-x-full lg:translate-x-0'}
          `}
        >
          <nav className="flex-1 px-3 py-4 space-y-1">
            <p className="px-3 py-1 text-xs font-semibold text-gray-400 uppercase tracking-wider mb-2">
              Navigation
            </p>
            {NAV_ITEMS.map(({ id, label, icon: Icon, disabled }) => (
              <button
                key={id}
                onClick={() => {
                  if (!disabled) {
                    setActiveNav(id)
                    setSidebarOpen(false)
                  }
                }}
                disabled={disabled}
                className={`
                  w-full flex items-center gap-2.5 px-3 py-2 rounded-md text-sm transition-colors text-left
                  ${
                    activeNav === id
                      ? 'bg-gray-100 border border-gray-300 text-gray-900 font-medium'
                      : 'text-gray-700 hover:bg-gray-50'
                  }
                  ${disabled ? 'opacity-40 cursor-not-allowed' : 'cursor-pointer'}
                `}
              >
                <Icon className="w-5 h-5 text-gray-500 flex-shrink-0" />
                <span>{label}</span>
                {disabled && (
                  <span className="ml-auto text-xs text-gray-400">Soon</span>
                )}
              </button>
            ))}
          </nav>

          <div className="px-4 py-3 border-t border-gray-100">
            <p className="text-xs text-gray-400">
              Last updated:{' '}
              {lastRefresh.toLocaleTimeString([], {
                hour: '2-digit',
                minute: '2-digit',
              })}
            </p>
          </div>
        </aside>

        {/* Main content */}
        <main className="flex-1 overflow-auto p-4 lg:p-6 space-y-6">
          {activeNav === 'releases' && (
            <>
              <div className="flex items-center justify-between">
                <div>
                  <h2 className="text-xl font-semibold text-gray-900">Releases</h2>
                  <p className="text-sm text-gray-500">
                    Manage promotions across{' '}
                    {stages.length > 0
                      ? [...new Set(stages.flatMap((s) => [s.source, s.target]))].join(' → ')
                      : 'your configured stages'}
                  </p>
                </div>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={fetchRepos}
                  disabled={reposLoading}
                  className="flex items-center gap-1.5"
                >
                  <RefreshCw className={`w-4 h-4 ${reposLoading ? 'animate-spin' : ''}`} />
                  Refresh
                </Button>
              </div>

              <RepoTable
                repos={repos}
                stages={stages}
                loading={reposLoading}
                error={reposError}
                onRefresh={fetchRepos}
                onOptimisticPR={applyOptimisticPR}
              />

              <ReleaseNotes repos={repos} />
            </>
          )}

          {activeNav === 'history' && (
            <>
              <div>
                <h2 className="text-xl font-semibold text-gray-900">Release History</h2>
                <p className="text-sm text-gray-500">
                  Merged releases per repository and environment
                </p>
              </div>
              <ReleaseHistory />
            </>
          )}

          {activeNav === 'notes' && (
            <>
              <div>
                <h2 className="text-xl font-semibold text-gray-900">Release Notes</h2>
                <p className="text-sm text-gray-500">
                  All releases across repos — searchable and filterable
                </p>
              </div>
              <AllReleaseNotes />
            </>
          )}

          {activeNav === 'activity' && (
            <>
              <div>
                <h2 className="text-xl font-semibold text-gray-900">Activity Feed</h2>
                <p className="text-sm text-gray-500">
                  Recent PR and workflow events
                </p>
              </div>
              <ActivityFeed />
            </>
          )}
        </main>
      </div>
    </div>
  )
}
