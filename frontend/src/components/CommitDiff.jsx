import React from 'react'
import { ExternalLink } from 'lucide-react'
import { extractLinearTickets, linearURL, formatRelativeTime } from '../lib/utils'

export default function CommitDiff({ compare, loading, error }) {
  if (loading) {
    return (
      <div className="space-y-2">
        {[1, 2, 3].map((i) => (
          <div key={i} className="h-8 bg-gray-100 rounded animate-pulse" />
        ))}
      </div>
    )
  }

  if (error) {
    return (
      <p className="text-sm text-red-600 py-2">
        Failed to load commits: {error}
      </p>
    )
  }

  if (!compare) return null

  const { ahead_by, commits = [], base_ref, head_ref } = compare

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between text-sm text-gray-600">
        <span>
          <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded text-xs">{head_ref}</span>
          {' '}is{' '}
          <span className="font-semibold text-gray-900">{ahead_by} commit{ahead_by !== 1 ? 's' : ''}</span>
          {' '}ahead of{' '}
          <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded text-xs">{base_ref}</span>
        </span>
      </div>

      {commits.length === 0 ? (
        <p className="text-sm text-gray-500 italic">No commits to show.</p>
      ) : (
        <div className="border border-gray-200 rounded-lg overflow-hidden divide-y divide-gray-100">
          {commits.map((commit) => {
            const sha = commit.short_sha || (commit.sha || '').substring(0, 7)
            const firstLine = (commit.message || '').split('\n')[0]
            const tickets = commit.linear_ids || extractLinearTickets(commit.message || '')
            const date = commit.date ? formatRelativeTime(commit.date) : ''

            return (
              <div key={commit.sha} className="flex items-start gap-3 px-3 py-2 hover:bg-gray-50">
                <a
                  href={commit.url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="font-mono text-xs text-blue-600 hover:underline shrink-0 mt-0.5"
                >
                  {sha}
                </a>
                <div className="flex-1 min-w-0">
                  <p className="text-sm text-gray-800 truncate">{firstLine}</p>
                  <div className="flex items-center gap-2 mt-0.5">
                    <span className="text-xs text-gray-400">{commit.author}</span>
                    {date && <span className="text-xs text-gray-400">· {date}</span>}
                    {tickets.map((t) => (
                      <a
                        key={t}
                        href={linearURL(t)}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="text-xs text-purple-600 hover:underline inline-flex items-center gap-0.5"
                      >
                        {t}
                        <ExternalLink className="w-2.5 h-2.5" />
                      </a>
                    ))}
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      )}
    </div>
  )
}
