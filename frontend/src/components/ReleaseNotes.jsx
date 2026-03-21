import React, { useState } from 'react'
import { FileText, ExternalLink } from 'lucide-react'
import { marked } from 'marked'

// Configure marked for safe rendering
marked.setOptions({ breaks: true, gfm: true })

export default function ReleaseNotes({ repos }) {
  const repo = repos?.find((r) => r.name === 'ai-3d-sandbox')
  if (!repo) return null

  return (
    <div className="rounded-lg border border-gray-200 bg-white overflow-hidden">
      <div className="px-4 py-3 border-b border-gray-100">
        <h3 className="text-sm font-semibold text-gray-900 flex items-center gap-2">
          <FileText className="w-4 h-4 text-gray-500" />
          Release Notes
          <span className="text-xs font-normal text-gray-400">Stem Studio</span>
        </h3>
        <p className="text-xs text-gray-400 mt-0.5">Latest GitHub releases per branch</p>
      </div>
      <div className="p-4">
        <RepoReleaseNotes repo={repo} />
      </div>
    </div>
  )
}

function RepoReleaseNotes({ repo }) {
  const branches = ['development', 'staging', 'main']
  if (repo.has_lts) branches.push('lts')
  const releases = repo.latest_releases || {}

  return (
    <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
      {branches.map((branch) => {
        const rel = releases[branch]
        return (
          <BranchReleaseCard key={branch} branch={branch} release={rel} />
        )
      })}
    </div>
  )
}

function BranchReleaseCard({ branch, release }) {
  const [expanded, setExpanded] = useState(false)

  return (
    <div className="border border-gray-200 rounded-lg p-3 space-y-2">
      <div className="flex items-center justify-between">
        <span className="text-xs font-semibold text-gray-700 font-mono">{branch}</span>
        {release ? (
          <a
            href={release.html_url}
            target="_blank"
            rel="noopener noreferrer"
            className="text-xs text-blue-500 hover:underline flex items-center gap-0.5"
          >
            {release.tag_name}
            <ExternalLink className="w-3 h-3 ml-0.5" />
          </a>
        ) : (
          <span className="text-xs text-gray-300">no release</span>
        )}
      </div>

      {release ? (
        <>
          <p className="text-xs text-gray-500">{release.name}</p>
          <p className="text-xs text-gray-400">
            {new Date(release.published_at).toLocaleDateString('en-US', {
              month: 'short', day: 'numeric', year: 'numeric'
            })}
          </p>
          {release.body && (
            <>
              <button
                className="text-xs text-blue-500 hover:underline"
                onClick={() => setExpanded((v) => !v)}
              >
                {expanded ? '▲ Hide notes' : '▼ Show notes'}
              </button>
              {expanded && (
                <div
                  className="prose prose-xs max-w-none text-xs text-gray-700 border-t border-gray-100 pt-2 mt-1 [&_h2]:text-xs [&_h2]:font-semibold [&_h2]:mt-2 [&_ul]:pl-4 [&_li]:list-disc [&_code]:bg-gray-100 [&_code]:px-1 [&_code]:rounded"
                  dangerouslySetInnerHTML={{ __html: marked.parse(release.body) }}
                />
              )}
            </>
          )}
        </>
      ) : (
        <p className="text-xs text-gray-400 italic">No releases yet</p>
      )}
    </div>
  )
}
