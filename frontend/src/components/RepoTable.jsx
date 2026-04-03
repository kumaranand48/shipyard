import React, { useState } from 'react'
import { CheckCircle, XCircle, AlertCircle, Wrench } from 'lucide-react'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from './ui/table'
import { Badge } from './ui/badge'
import { Button } from './ui/button'
import { Tooltip, TooltipContent, TooltipTrigger, TooltipProvider } from './ui/tooltip'
import PromotionCell from './PromotionCell'
import PromoteModal from './PromoteModal'
import HotfixModal from './HotfixModal'
import DriftWarning from './DriftWarning'
import QuickLinks from './QuickLinks'

export default function RepoTable({ repos, loading, error, onRefresh, onOptimisticPR }) {
  const [promoteModal, setPromoteModal] = useState(null) // { repo, stage }
  const [hotfixModal, setHotfixModal] = useState(null) // { repo }

  if (loading) {
    return (
      <div className="rounded-lg border border-gray-200 overflow-hidden bg-white">
        <div className="p-4 space-y-3">
          {[1, 2, 3, 4].map((i) => (
            <div key={i} className="flex gap-4">
              <div className="h-6 bg-gray-100 rounded w-24 animate-pulse" />
              <div className="h-6 bg-gray-100 rounded w-28 animate-pulse" />
              <div className="h-6 bg-gray-100 rounded w-28 animate-pulse" />
              <div className="h-6 bg-gray-100 rounded w-28 animate-pulse" />
              <div className="h-6 bg-gray-100 rounded w-20 animate-pulse" />
            </div>
          ))}
        </div>
      </div>
    )
  }

  if (error) {
    return (
      <div className="rounded-lg border border-red-200 bg-red-50 p-4 flex items-start gap-3">
        <XCircle className="w-5 h-5 text-red-500 mt-0.5 shrink-0" />
        <div>
          <p className="text-sm font-medium text-red-800">Failed to load repositories</p>
          <p className="text-sm text-red-600">{error}</p>
          <Button
            variant="outline"
            size="sm"
            className="mt-2"
            onClick={onRefresh}
          >
            Retry
          </Button>
        </div>
      </div>
    )
  }

  if (!repos || repos.length === 0) {
    return (
      <div className="rounded-lg border border-gray-200 bg-white p-8 text-center">
        <p className="text-gray-500">No repositories configured.</p>
      </div>
    )
  }

  return (
    <TooltipProvider>
      <div className="rounded-lg border border-gray-200 overflow-hidden bg-white">
        <Table>
          <TableHeader>
            <TableRow className="bg-gray-50">
              <TableHead className="w-40">Repo</TableHead>
              <TableHead>Dev → Staging</TableHead>
              <TableHead>Staging → Main</TableHead>
              <TableHead>Main → LTS</TableHead>
              <TableHead className="w-28">Health</TableHead>
              <TableHead className="w-32">Actions</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {repos.map((repo) => (
              <RepoRow
                key={repo.name}
                repo={repo}
                onPromote={(stage) =>
                  setPromoteModal({ repo, stage })
                }
                onHotfix={() => setHotfixModal({ repo })}
              />
            ))}
          </TableBody>
        </Table>
      </div>

      {/* Promote Modal */}
      {promoteModal && (
        <PromoteModal
          open={true}
          onClose={() => setPromoteModal(null)}
          repo={promoteModal.repo}
          stage={promoteModal.stage}
          onSuccess={(result) => {
            onOptimisticPR?.(promoteModal.repo.name, promoteModal.stage, result?.pr_number, result?.pr_url)
            setPromoteModal(null)
            onRefresh?.()
          }}
        />
      )}

      {/* Hotfix Modal */}
      {hotfixModal && (
        <HotfixModal
          open={true}
          onClose={() => setHotfixModal(null)}
          repo={hotfixModal.repo}
          onSuccess={() => {
            setHotfixModal(null)
            onRefresh?.()
          }}
        />
      )}
    </TooltipProvider>
  )
}

function RepoRow({ repo, onPromote, onHotfix }) {
  const stages = repo.stages || {}
  const devStage = stages['dev-to-staging']
  const stagingStage = stages['staging-to-main']
  const ltsStage = stages['main-to-lts']

  // Overall health: take the worst status across branches
  const allWorkflowStatuses = Object.values(stages).map(
    (s) => s.workflow_health?.status || 'unknown'
  )
  const overallHealth = deriveOverallHealth(allWorkflowStatuses)

  return (
    <TableRow>
      {/* Repo name */}
      <TableCell>
        <div className="flex flex-col gap-0.5">
          <span className="font-medium text-sm text-gray-900">{repo.label}</span>
          {repo.drift_warnings?.filter(w => !(w.head === 'main' && w.base === 'lts')).length > 0 && (
            <DriftWarning warnings={repo.drift_warnings.filter(w => !(w.head === 'main' && w.base === 'lts'))} />
          )}
          <QuickLinks repo={repo} />
        </div>
      </TableCell>

      {/* Dev → Staging */}
      <TableCell>
        <PromotionCell
          stage={devStage}
          repo={repo}
          onPromote={(stage) => onPromote(stage)}
        />
      </TableCell>

      {/* Staging → Main */}
      <TableCell>
        <PromotionCell
          stage={stagingStage}
          repo={repo}
          onPromote={(stage) => onPromote(stage)}
        />
      </TableCell>

      {/* Main → LTS */}
      <TableCell>
        {repo.has_lts ? (
          <PromotionCell
            stage={ltsStage}
            repo={repo}
            onPromote={(stage) => onPromote(stage)}
          />
        ) : (
          <Tooltip>
            <TooltipTrigger>
              <span className="text-xs text-gray-300">No LTS</span>
            </TooltipTrigger>
            <TooltipContent>This repo does not have an lts branch</TooltipContent>
          </Tooltip>
        )}
      </TableCell>

      {/* Health */}
      <TableCell>
        <HealthBadge status={overallHealth} />
      </TableCell>

      {/* Actions */}
      <TableCell>
        <Button
          variant="outline"
          size="sm"
          className="h-7 text-xs flex items-center gap-1"
          onClick={onHotfix}
        >
          <Wrench className="w-3 h-3" />
          Hotfix
        </Button>
      </TableCell>
    </TableRow>
  )
}

function HealthBadge({ status }) {
  switch (status) {
    case 'success':
      return (
        <Badge variant="success" className="flex items-center gap-1 w-fit">
          <CheckCircle className="w-3 h-3" />
          Healthy
        </Badge>
      )
    case 'failure':
      return (
        <Badge variant="error" className="flex items-center gap-1 w-fit">
          <XCircle className="w-3 h-3" />
          Failed
        </Badge>
      )
    case 'in_progress':
      return (
        <Badge variant="warning" className="flex items-center gap-1 w-fit">
          <span className="w-3 h-3 border-2 border-orange-500 border-t-transparent rounded-full animate-spin" />
          Building
        </Badge>
      )
    default:
      return (
        <Badge variant="muted" className="flex items-center gap-1 w-fit">
          <AlertCircle className="w-3 h-3" />
          Unknown
        </Badge>
      )
  }
}

function deriveOverallHealth(statuses) {
  if (statuses.includes('failure')) return 'failure'
  if (statuses.includes('in_progress')) return 'in_progress'
  if (statuses.every((s) => s === 'success')) return 'success'
  return 'unknown'
}
