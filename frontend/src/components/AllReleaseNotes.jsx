import React, { useState, useEffect } from 'react'
import { Search, ExternalLink, ChevronDown, ChevronRight } from 'lucide-react'
import { get } from '../api/client'
import { marked } from 'marked'

marked.setOptions({ breaks: true, gfm: true })

const BRANCHES = ['development', 'staging', 'main', 'lts']

export default function AllReleaseNotes() {
  const [data, setData] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState(null)
  const [search, setSearch] = useState('')
  const [filterRepo, setFilterRepo] = useState('all')
  const [filterBranch, setFilterBranch] = useState('all')

  useEffect(() => {
    get('/api/releases')
      .then((d) => { setData(d || []); setLoading(false) })
      .catch((e) => { setError(e.message); setLoading(false) })
  }, [])

  if (loading) return <div className="text-sm text-gray-400 p-4">Loading release notes...</div>
  if (error) return <div className="text-sm text-red-500 p-4">{error}</div>

  // Flatten releases with repo context
  const allReleases = data.flatMap((repo) =>
    (repo.releases || []).map((rel) => ({
      ...rel,
      repoName: repo.name,
      repoLabel: repo.label,
      branch: guessBranch(rel.tag_name),
    }))
  )

  const filtered = allReleases.filter((rel) => {
    if (filterRepo !== 'all' && rel.repoName !== filterRepo) return false
    if (filterBranch !== 'all' && rel.branch !== filterBranch) return false
    if (search) {
      const q = search.toLowerCase()
      if (!rel.name?.toLowerCase().includes(q) && !rel.body?.toLowerCase().includes(q) && !rel.tag_name?.toLowerCase().includes(q)) return false
    }
    return true
  })

  return (
    <div className="space-y-4">
      {/* Filters */}
      <div className="flex items-center gap-3 flex-wrap">
        <div className="relative">
          <Search className="w-3.5 h-3.5 absolute left-2 top-1/2 -translate-y-1/2 text-gray-400" />
          <input
            type="text"
            placeholder="Search notes..."
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="pl-7 pr-3 py-1.5 text-xs border border-gray-200 rounded-md focus:outline-none focus:ring-1 focus:ring-gray-300 w-48"
          />
        </div>
        <select
          value={filterRepo}
          onChange={(e) => setFilterRepo(e.target.value)}
          className="text-xs border border-gray-200 rounded-md px-2 py-1.5 focus:outline-none"
        >
          <option value="all">All repos</option>
          {data.map((r) => (
            <option key={r.name} value={r.name}>{r.label}</option>
          ))}
        </select>
        <select
          value={filterBranch}
          onChange={(e) => setFilterBranch(e.target.value)}
          className="text-xs border border-gray-200 rounded-md px-2 py-1.5 focus:outline-none"
        >
          <option value="all">All branches</option>
          {BRANCHES.map((b) => <option key={b} value={b}>{b}</option>)}
        </select>
        <span className="text-xs text-gray-400">{filtered.length} releases</span>
      </div>

      {/* Release list */}
      <div className="space-y-3">
        {filtered.length === 0 && (
          <p className="text-xs text-gray-400 italic">No releases match your filters.</p>
        )}
        {filtered.map((rel) => (
          <ReleaseNoteCard key={`${rel.repoName}-${rel.tag_name}`} release={rel} />
        ))}
      </div>
    </div>
  )
}

function ReleaseNoteCard({ release }) {
  const [expanded, setExpanded] = useState(false)

  return (
    <div className="rounded-lg border border-gray-200 bg-white overflow-hidden">
      <div className="px-4 py-3 flex items-start justify-between gap-3">
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2 flex-wrap">
            <span className="text-xs font-semibold text-gray-900">{release.name || release.tag_name}</span>
            <span className="text-xs bg-gray-100 text-gray-600 px-1.5 py-0.5 rounded font-mono">{release.tag_name}</span>
            <span className="text-xs text-gray-400">{release.repoLabel}</span>
            {release.branch && (
              <span className="text-xs bg-blue-50 text-blue-600 px-1.5 py-0.5 rounded">{release.branch}</span>
            )}
          </div>
          <p className="text-xs text-gray-400 mt-0.5">
            {new Date(release.published_at).toLocaleDateString('en-US', {
              month: 'long', day: 'numeric', year: 'numeric',
            })}
          </p>
        </div>
        <div className="flex items-center gap-2 shrink-0">
          <a
            href={release.html_url}
            target="_blank"
            rel="noopener noreferrer"
            className="text-xs text-blue-500 hover:underline flex items-center gap-0.5"
          >
            <ExternalLink className="w-3 h-3" />
            View
          </a>
          {release.body && (
            <button
              onClick={() => setExpanded((v) => !v)}
              className="text-gray-400 hover:text-gray-600"
            >
              {expanded ? <ChevronDown className="w-4 h-4" /> : <ChevronRight className="w-4 h-4" />}
            </button>
          )}
        </div>
      </div>
      {expanded && release.body && (
        <div
          className="border-t border-gray-100 px-4 py-3 prose prose-sm max-w-none text-xs text-gray-700 [&_h2]:text-xs [&_h2]:font-semibold [&_h2]:mt-3 [&_ul]:pl-4 [&_li]:list-disc [&_code]:bg-gray-100 [&_code]:px-1 [&_code]:rounded"
          dangerouslySetInnerHTML={{ __html: marked.parse(release.body) }}
        />
      )}
    </div>
  )
}

function guessBranch(tagName) {
  if (!tagName) return null
  for (const b of ['development', 'staging', 'main', 'lts']) {
    if (tagName.startsWith(b + '-')) return b
  }
  return null
}
