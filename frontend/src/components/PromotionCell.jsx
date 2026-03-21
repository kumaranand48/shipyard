import React, { useState } from 'react'
import {
  GitPullRequest,
  CheckCircle,
  XCircle,
  Lock,
  Plus,
  ExternalLink,
} from 'lucide-react'
import { Badge } from './ui/badge'
import { Button } from './ui/button'
import { Tooltip, TooltipContent, TooltipTrigger, TooltipProvider } from './ui/tooltip'

function getDisplayState(stage) {
  if (!stage) return 'unknown'
  const { pr, workflow_health, source_workflow_health, blocked } = stage
  const twh = workflow_health?.status
  const swh = source_workflow_health?.status

  // Target branch post-merge deploy pipeline takes highest priority
  if (!pr && twh === 'in_progress') return 'target_building'
  if (!pr && twh === 'failure') return 'target_failed'

  // Open PR
  if (pr) return 'pr_open'

  // Source branch pipeline running (e.g. development build after a push)
  if (swh === 'in_progress') return 'source_building'

  // All in sync and last deploy succeeded
  if (twh === 'success' && stage.commits_ahead === 0) return 'deployed'

  if (blocked) return 'blocked'
  return 'available'
}

function timeAgo(isoString) {
  if (!isoString) return ''
  const diffMs = Date.now() - new Date(isoString).getTime()
  const mins = Math.floor(diffMs / 60_000)
  if (mins < 1) return 'just now'
  if (mins < 60) return `${mins}m ago`
  const hrs = Math.floor(mins / 60)
  if (hrs < 24) return `${hrs}h ago`
  return `${Math.floor(hrs / 24)}d ago`
}

export default function PromotionCell({ stage, repo, onPromote }) {
  const [logsOpen, setLogsOpen] = useState(false)

  if (!stage) {
    return <span className="text-xs text-gray-400">—</span>
  }

  const displayState = getDisplayState(stage)
  const { pr, workflow_health, source_workflow_health, blocked, block_reason, commits_ahead } = stage

  return (
    <TooltipProvider>
      <div className="flex flex-col gap-1 min-w-[120px]">

        {/* ── AVAILABLE: Create PR ── */}
        {displayState === 'available' && (
          <>
            <Button
              size="sm"
              className="h-6 text-xs px-2 w-fit"
              onClick={() => onPromote?.(stage.stage)}
            >
              <Plus className="w-3 h-3 mr-1" />
              Create PR
            </Button>
            {commits_ahead > 0 && (
              <span className="text-xs text-gray-400">
                {commits_ahead} commit{commits_ahead !== 1 ? 's' : ''} ahead
              </span>
            )}
          </>
        )}

        {/* ── BLOCKED ── */}
        {displayState === 'blocked' && (
          <Tooltip>
            <TooltipTrigger asChild>
              <span>
                <Button
                  size="sm"
                  variant="outline"
                  className="h-6 text-xs px-2 w-fit text-gray-400 border-gray-200 cursor-not-allowed opacity-60"
                  disabled
                >
                  <Lock className="w-3 h-3 mr-1" />
                  Blocked
                </Button>
              </span>
            </TooltipTrigger>
            <TooltipContent>{block_reason || 'Previous stage not healthy'}</TooltipContent>
          </Tooltip>
        )}

        {/* ── PR OPEN ── */}
        {displayState === 'pr_open' && pr && (
          <div className="flex flex-col gap-0.5">
            <div className="flex items-center gap-1.5 flex-wrap">
              <a
                href={pr.url}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex items-center gap-1 text-xs text-blue-600 hover:underline"
              >
                <GitPullRequest className="w-3.5 h-3.5" />
                #{pr.number}
              </a>
              <PRStatusBadge status={pr.status} />
            </div>
            {pr.files_changed > 0 && (
              <a
                href={`${pr.url}/files`}
                target="_blank"
                rel="noopener noreferrer"
                className="text-xs text-gray-400 hover:text-gray-600 hover:underline"
              >
                {pr.files_changed} files (+{pr.additions} / -{pr.deletions})
              </a>
            )}
          </div>
        )}

        {/* ── SOURCE BUILDING (pipeline running on source branch) ── */}
        {displayState === 'source_building' && (
          <div className="flex flex-col gap-0.5">
            <div className="flex items-center gap-1.5">
              <span className="relative flex h-2.5 w-2.5">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-blue-400 opacity-75" />
                <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-blue-500" />
              </span>
              <span className="text-xs text-gray-600 font-medium">Pipeline running...</span>
              {source_workflow_health?.run_url && (
                <a href={source_workflow_health.run_url} target="_blank" rel="noopener noreferrer" className="text-gray-400 hover:text-gray-600">
                  <ExternalLink className="w-3 h-3" />
                </a>
              )}
            </div>
            <span className="text-xs text-gray-400">Promote once pipeline passes</span>
          </div>
        )}

        {/* ── TARGET BUILDING (deploy running on target after merge) ── */}
        {displayState === 'target_building' && (
          <div className="flex flex-col gap-0.5">
            <div className="flex items-center gap-1.5">
              <span className="relative flex h-2.5 w-2.5">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-green-400 opacity-75" />
                <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-green-500" />
              </span>
              <span className="text-xs text-gray-700 font-medium">Deploying...</span>
            </div>
            <PipelineJobs jobs={workflow_health?.jobs} runUrl={workflow_health?.run_url} />
          </div>
        )}

        {/* ── DEPLOYED ── */}
        {displayState === 'deployed' && (
          <div className="flex flex-col gap-0.5">
            <div className="flex items-center gap-1.5">
              <CheckCircle className="w-3.5 h-3.5 text-green-500 shrink-0" />
              <span className="text-xs text-gray-700 font-medium">Deployed</span>
              {workflow_health?.completed_at && (
                <span className="text-xs text-gray-400">
                  {timeAgo(workflow_health.completed_at)}
                </span>
              )}
              {workflow_health?.run_url && (
                <a href={workflow_health.run_url} target="_blank" rel="noopener noreferrer" className="text-gray-400 hover:text-gray-600">
                  <ExternalLink className="w-3 h-3" />
                </a>
              )}
            </div>
            <PipelineJobs jobs={workflow_health?.jobs} runUrl={workflow_health?.run_url} />
          </div>
        )}

        {/* ── FAILED ── */}
        {(displayState === 'failed' || displayState === 'target_failed') && (
          <div className="flex flex-col gap-0.5">
            <div className="flex items-center gap-1.5">
              <XCircle className="w-3.5 h-3.5 text-red-500 shrink-0" />
              <span className="text-xs text-red-700 font-medium">Failed</span>
              {workflow_health?.run_url && (
                <a
                  href={workflow_health.run_url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="text-xs text-red-500 hover:text-red-700 hover:underline flex items-center gap-0.5"
                >
                  <ExternalLink className="w-3 h-3" />
                  logs
                </a>
              )}
            </div>
            <PipelineJobs jobs={workflow_health?.jobs} runUrl={workflow_health?.run_url} />
            {/* Still allow creating a new PR to re-trigger if commits are ahead */}
            {commits_ahead > 0 && (
              <Button
                size="sm"
                variant="outline"
                className="h-6 text-xs px-2 w-fit border-red-200 text-red-600 hover:bg-red-50"
                onClick={() => onPromote?.(stage.stage)}
              >
                <Plus className="w-3 h-3 mr-1" />
                Re-promote
              </Button>
            )}
          </div>
        )}

      </div>
    </TooltipProvider>
  )
}

function PipelineJobs({ jobs, runUrl }) {
  if (!jobs || jobs.length === 0) return null

  function jobIcon(job) {
    if (job.status === 'in_progress') return <span className="inline-block w-2 h-2 rounded-full bg-blue-400 animate-pulse" />
    if (job.status === 'queued') return <span className="inline-block w-2 h-2 rounded-full bg-gray-300" />
    if (job.conclusion === 'success') return <span className="inline-block w-2 h-2 rounded-full bg-green-500" />
    if (job.conclusion === 'failure') return <span className="inline-block w-2 h-2 rounded-full bg-red-500" />
    if (job.conclusion === 'skipped') return <span className="inline-block w-2 h-2 rounded-full bg-gray-200" />
    return <span className="inline-block w-2 h-2 rounded-full bg-gray-300" />
  }

  function fmtDur(s) {
    if (!s) return ''
    if (s < 60) return `${s}s`
    return `${Math.floor(s / 60)}m${s % 60 > 0 ? (s % 60) + 's' : ''}`
  }

  const failedJob = jobs.find((j) => j.conclusion === 'failure')

  return (
    <TooltipProvider>
      <div className="flex items-center gap-0.5 flex-wrap mt-0.5">
        {jobs.map((job, i) => (
          <Tooltip key={job.name}>
            <TooltipTrigger asChild>
              <span className="flex items-center gap-0.5 cursor-default">
                {jobIcon(job)}
                {i < jobs.length - 1 && <span className="text-gray-200 text-xs">›</span>}
              </span>
            </TooltipTrigger>
            <TooltipContent side="bottom" className="text-xs">
              {job.name}{job.duration_s > 0 ? ` · ${fmtDur(job.duration_s)}` : ''}
            </TooltipContent>
          </Tooltip>
        ))}
        {failedJob && (
          <span className="text-xs text-red-500 ml-1">{failedJob.name} failed</span>
        )}
        {runUrl && (
          <a href={runUrl} target="_blank" rel="noopener noreferrer" className="ml-1 text-gray-400 hover:text-gray-600">
            <ExternalLink className="w-3 h-3" />
          </a>
        )}
      </div>
    </TooltipProvider>
  )
}

function PRStatusBadge({ status }) {
  switch (status) {
    case 'approved':
      return <Badge variant="success">Approved</Badge>
    case 'changes_requested':
      return <Badge variant="error">Changes</Badge>
    case 'open':
    default:
      return <Badge variant="info">Open</Badge>
  }
}
