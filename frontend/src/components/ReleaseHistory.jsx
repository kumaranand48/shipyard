import React, { useState, useEffect } from 'react'
import {
  ChevronDown, ChevronRight, GitMerge, ExternalLink,
  CheckCircle, XCircle, Loader, Clock, GitPullRequest,
} from 'lucide-react'
import { get } from '../api/client'
import { marked } from 'marked'

marked.setOptions({ breaks: true, gfm: true })

const STAGES = [
  { id: 'dev-to-staging', label: 'Dev → Staging' },
  { id: 'staging-to-main', label: 'Staging → Main' },
  { id: 'main-to-lts', label: 'Main → LTS' },
]

export default function ReleaseHistory() {
  const [data, setData] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)
  const [activeStage, setActiveStage] = useState('dev-to-staging')

  useEffect(() => {
    get('/api/history')
      .then((d) => { setData(d || []); setLoading(false) })
      .catch((e) => { setError(e.message); setLoading(false) })
  }, [])

  if (loading) return <div className="text-sm text-gray-400 p-4">Loading release history...</div>
  if (error) return <div className="text-sm text-red-500 p-4">{error}</div>

  return (
    <div className="space-y-4">
      {/* Stage tabs */}
      <div className="flex gap-1 border-b border-gray-200">
        {STAGES.map((s) => (
          <button
            key={s.id}
            onClick={() => setActiveStage(s.id)}
            className={`px-4 py-2 text-sm font-medium border-b-2 transition-colors ${
              activeStage === s.id
                ? 'border-gray-900 text-gray-900'
                : 'border-transparent text-gray-500 hover:text-gray-700'
            }`}
          >
            {s.label}
          </button>
        ))}
      </div>

      {/* Repo columns */}
      <div className="grid grid-cols-1 lg:grid-cols-2 xl:grid-cols-4 gap-4">
        {data.map((repo) => {
          const stage = repo.stages?.find((s) => s.stage === activeStage)
          return (
            <RepoReleaseColumn
              key={repo.name}
              repoLabel={repo.label}
              stage={stage}
            />
          )
        })}
      </div>
    </div>
  )
}

function RepoReleaseColumn({ repoLabel, stage }) {
  const releases = stage?.releases || []

  return (
    <div className="rounded-lg border border-gray-200 bg-white overflow-hidden">
      <div className="px-3 py-2 border-b border-gray-100 bg-gray-50">
        <span className="text-xs font-semibold text-gray-700">{repoLabel}</span>
        <span className="ml-2 text-xs text-gray-400">{releases.length} releases</span>
      </div>
      <div className="divide-y divide-gray-100 max-h-[600px] overflow-y-auto">
        {releases.length === 0 ? (
          <p className="text-xs text-gray-400 italic p-3">No releases yet</p>
        ) : (
          releases.map((rel, i) => (
            <ReleaseCard key={rel.pr_number} release={rel} isLatest={i === 0} />
          ))
        )}
      </div>
    </div>
  )
}

function ReleaseCard({ release, isLatest }) {
  const [expanded, setExpanded] = useState(false)

  return (
    <div className={`p-3 ${isLatest ? 'bg-green-50/50' : ''}`}>
      <div className="flex items-start gap-2">
        <WorkflowIcon status={release.workflow_status} />
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-1.5 flex-wrap">
            <a
              href={release.pr_url}
              target="_blank"
              rel="noopener noreferrer"
              className="text-xs font-medium text-blue-600 hover:underline flex items-center gap-0.5"
            >
              <GitPullRequest className="w-3 h-3" />
              #{release.pr_number}
            </a>
            {isLatest && (
              <span className="text-xs bg-green-100 text-green-700 px-1.5 py-0.5 rounded font-medium">
                latest
              </span>
            )}
          </div>
          <p className="text-xs text-gray-700 mt-0.5 line-clamp-2">{release.title}</p>
          <div className="flex items-center gap-2 mt-1 text-xs text-gray-400">
            <span className="flex items-center gap-0.5">
              <Clock className="w-3 h-3" />
              {formatDate(release.merged_at)}
            </span>
            <span>by {release.merged_by}</span>
            <span className="font-mono">{release.merge_sha?.substring(0, 7)}</span>
          </div>
          {release.workflow_url && (
            <a
              href={release.workflow_url}
              target="_blank"
              rel="noopener noreferrer"
              className="text-xs text-gray-400 hover:text-gray-600 flex items-center gap-0.5 mt-1"
            >
              <ExternalLink className="w-3 h-3" />
              View pipeline
            </a>
          )}
        </div>
      </div>
    </div>
  )
}

function WorkflowIcon({ status }) {
  switch (status) {
    case 'success': return <CheckCircle className="w-4 h-4 text-green-500 shrink-0 mt-0.5" />
    case 'failure': return <XCircle className="w-4 h-4 text-red-500 shrink-0 mt-0.5" />
    case 'in_progress': return <Loader className="w-4 h-4 text-blue-500 shrink-0 mt-0.5 animate-spin" />
    default: return <div className="w-4 h-4 rounded-full border-2 border-gray-200 shrink-0 mt-0.5" />
  }
}

function formatDate(isoString) {
  if (!isoString) return '—'
  return new Date(isoString).toLocaleDateString('en-US', {
    month: 'short', day: 'numeric', year: 'numeric',
  })
}
