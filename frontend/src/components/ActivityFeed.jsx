import React, { useState, useEffect, useCallback } from 'react'
import {
  GitPullRequest,
  GitMerge,
  CheckCircle,
  XCircle,
  Loader,
  RefreshCw,
} from 'lucide-react'
import { Button } from './ui/button'
import { get } from '../api/client'
import { formatRelativeTime } from '../lib/utils'

const EVENT_CONFIG = {
  pr_created: { icon: GitPullRequest, colorClass: 'text-blue-500', bgClass: 'bg-blue-50' },
  pr_merged: { icon: GitMerge, colorClass: 'text-green-500', bgClass: 'bg-green-50' },
  workflow_success: { icon: CheckCircle, colorClass: 'text-green-500', bgClass: 'bg-green-50' },
  workflow_failure: { icon: XCircle, colorClass: 'text-red-500', bgClass: 'bg-red-50' },
  workflow_in_progress: { icon: Loader, colorClass: 'text-blue-500', bgClass: 'bg-blue-50' },
}

export default function ActivityFeed() {
  const [events, setEvents] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)

  const fetchEvents = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const data = await get('/api/activity')
      setEvents(data || [])
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    fetchEvents()
  }, [fetchEvents])

  return (
    <div className="rounded-lg border border-gray-200 bg-white overflow-hidden">
      <div className="flex items-center justify-between px-4 py-3 border-b border-gray-100">
        <h3 className="text-sm font-semibold text-gray-900">Recent Activity</h3>
        <Button
          variant="ghost"
          size="sm"
          className="h-7 text-xs flex items-center gap-1"
          onClick={fetchEvents}
          disabled={loading}
        >
          <RefreshCw className={`w-3 h-3 ${loading ? 'animate-spin' : ''}`} />
          Refresh
        </Button>
      </div>

      {loading && (
        <div className="divide-y divide-gray-50">
          {[1, 2, 3, 4, 5].map((i) => (
            <div key={i} className="flex items-start gap-3 px-4 py-3">
              <div className="w-7 h-7 rounded-full bg-gray-100 animate-pulse shrink-0" />
              <div className="flex-1 space-y-1.5">
                <div className="h-4 bg-gray-100 rounded w-3/4 animate-pulse" />
                <div className="h-3 bg-gray-100 rounded w-1/2 animate-pulse" />
              </div>
            </div>
          ))}
        </div>
      )}

      {!loading && error && (
        <div className="px-4 py-6 text-center">
          <p className="text-sm text-red-600">{error}</p>
          <Button variant="outline" size="sm" className="mt-2" onClick={fetchEvents}>
            Retry
          </Button>
        </div>
      )}

      {!loading && !error && events.length === 0 && (
        <div className="px-4 py-8 text-center text-sm text-gray-400">
          No recent activity found.
        </div>
      )}

      {!loading && !error && events.length > 0 && (
        <div className="divide-y divide-gray-50 max-h-[600px] overflow-y-auto">
          {events.map((event, idx) => (
            <ActivityEvent key={idx} event={event} />
          ))}
        </div>
      )}
    </div>
  )
}

function ActivityEvent({ event }) {
  const config = EVENT_CONFIG[event.type] || {
    icon: GitPullRequest,
    colorClass: 'text-gray-400',
    bgClass: 'bg-gray-50',
  }
  const Icon = config.icon
  const isInProgress = event.type === 'workflow_in_progress'

  return (
    <div className="flex items-start gap-3 px-4 py-3 hover:bg-gray-50 transition-colors">
      <div className={`w-7 h-7 rounded-full ${config.bgClass} flex items-center justify-center shrink-0 mt-0.5`}>
        <Icon className={`w-4 h-4 ${config.colorClass} ${isInProgress ? 'animate-spin' : ''}`} />
      </div>
      <div className="flex-1 min-w-0">
        <div className="flex items-center gap-1.5 flex-wrap">
          <span className="text-xs font-medium text-gray-700">{event.repo_label}</span>
          {event.branch && (
            <>
              <span className="text-gray-300">·</span>
              <span className="text-xs font-mono bg-gray-100 px-1.5 py-0.5 rounded text-gray-600">
                {event.branch}
              </span>
            </>
          )}
        </div>
        <p className="text-sm text-gray-800 mt-0.5 truncate">{event.message}</p>
        <div className="flex items-center gap-2 mt-0.5">
          {event.actor && (
            <span className="text-xs text-gray-400">{event.actor}</span>
          )}
          {event.timestamp && (
            <span className="text-xs text-gray-400">
              · {formatRelativeTime(event.timestamp)}
            </span>
          )}
          {event.url && (
            <a
              href={event.url}
              target="_blank"
              rel="noopener noreferrer"
              className="text-xs text-blue-500 hover:underline"
            >
              View →
            </a>
          )}
        </div>
      </div>
    </div>
  )
}
