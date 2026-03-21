import React from 'react'
import { shortSHA } from '../lib/utils'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from './ui/table'

const BRANCHES = ['development', 'staging', 'main', 'lts']

export default function BranchComparison({ repos, loading }) {
  if (loading) {
    return (
      <div className="rounded-lg border border-gray-200 overflow-hidden bg-white p-4 space-y-3">
        {[1, 2, 3, 4].map((i) => (
          <div key={i} className="flex gap-4">
            {[1, 2, 3, 4, 5].map((j) => (
              <div key={j} className="h-5 bg-gray-100 rounded w-20 animate-pulse" />
            ))}
          </div>
        ))}
      </div>
    )
  }

  if (!repos || repos.length === 0) {
    return (
      <div className="rounded-lg border border-gray-200 bg-white p-6 text-center text-gray-500 text-sm">
        No repository data available.
      </div>
    )
  }

  return (
    <div className="rounded-lg border border-gray-200 overflow-hidden bg-white">
      <Table>
        <TableHeader>
          <TableRow className="bg-gray-50">
            <TableHead className="w-36">Repository</TableHead>
            {BRANCHES.map((b) => (
              <TableHead key={b} className="font-mono text-xs">
                {b}
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {repos.map((repo) => (
            <TableRow key={repo.name}>
              <TableCell>
                <div>
                  <div className="font-medium text-sm">{repo.label}</div>
                  <div className="text-xs text-gray-400 font-mono">{repo.name}</div>
                </div>
              </TableCell>
              {BRANCHES.map((branch) => {
                const sha = repo.branch_shas?.[branch]
                const stageEntry = getBranchStage(branch, repo)
                const commitsAhead = stageEntry?.commits_ahead || 0
                const hasDrift = commitsAhead > 0

                if (!sha && branch === 'lts' && !repo.has_lts) {
                  return (
                    <TableCell key={branch}>
                      <span className="text-xs text-gray-300">N/A</span>
                    </TableCell>
                  )
                }

                return (
                  <TableCell key={branch}>
                    {sha ? (
                      <div className="flex flex-col gap-0.5">
                        <span className="font-mono text-xs text-gray-700">
                          {shortSHA(sha)}
                        </span>
                        {hasDrift && branch !== 'development' && (
                          <span className="text-xs text-amber-600 font-medium">
                            +{commitsAhead} ahead
                          </span>
                        )}
                      </div>
                    ) : (
                      <span className="text-xs text-gray-300">—</span>
                    )}
                  </TableCell>
                )
              })}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

/**
 * Returns the stage where this branch is the source (i.e., commits_ahead tells us
 * how many commits this branch is ahead of the next branch down).
 */
function getBranchStage(branch, repo) {
  const stages = repo.stages || {}
  const stageMap = {
    development: 'dev-to-staging',
    staging: 'staging-to-main',
    main: 'main-to-lts',
  }
  const stageKey = stageMap[branch]
  return stageKey ? stages[stageKey] : null
}
