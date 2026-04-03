import React, { useState, useEffect, useCallback } from 'react'
import { Gamepad2, ExternalLink, CheckCircle, XCircle, RefreshCw } from 'lucide-react'
import { Button } from './ui/button'
import { Tooltip, TooltipContent, TooltipTrigger, TooltipProvider } from './ui/tooltip'
import GardenPartyModal from './GardenPartyModal'
import { get } from '../api/client'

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

function BuildSteps({ steps }) {
  if (!steps || steps.length === 0) return null

  function stepIcon(step) {
    if (step.status === 'in_progress') return <span className="inline-block w-2.5 h-2.5 rounded-full bg-blue-400 animate-pulse" />
    if (step.status === 'queued') return <span className="inline-block w-2.5 h-2.5 rounded-full bg-gray-300" />
    if (step.conclusion === 'success') return <span className="inline-block w-2.5 h-2.5 rounded-full bg-green-500" />
    if (step.conclusion === 'failure') return <span className="inline-block w-2.5 h-2.5 rounded-full bg-red-500" />
    return <span className="inline-block w-2.5 h-2.5 rounded-full bg-gray-300" />
  }

  function fmtDur(s) {
    if (!s) return ''
    if (s < 60) return `${s}s`
    return `${Math.floor(s / 60)}m${s % 60 > 0 ? (s % 60) + 's' : ''}`
  }

  return (
    <TooltipProvider>
      <div className="flex items-center gap-1 flex-wrap">
        {steps.map((step, i) => (
          <Tooltip key={step.name || i}>
            <TooltipTrigger asChild>
              <span className="flex items-center gap-0.5 cursor-default">
                {stepIcon(step)}
                {i < steps.length - 1 && <span className="text-gray-200 text-xs">&rsaquo;</span>}
              </span>
            </TooltipTrigger>
            <TooltipContent side="bottom" className="text-xs">
              {step.name}{step.duration_s > 0 ? ` \u00B7 ${fmtDur(step.duration_s)}` : ''}
            </TooltipContent>
          </Tooltip>
        ))}
      </div>
    </TooltipProvider>
  )
}

export default function GardenPartyCard() {
  const [info, setInfo] = useState(null)
  const [infoLoading, setInfoLoading] = useState(true)
  const [infoError, setInfoError] = useState(null)
  const [modalOpen, setModalOpen] = useState(false)
  const [buildJobId, setBuildJobId] = useState(null)
  const [buildStatus, setBuildStatus] = useState(null)

  const fetchInfo = useCallback(async () => {
    try {
      const data = await get('/api/gardenparty/info')
      setInfo(data)
      setInfoError(null)
    } catch (err) {
      setInfoError(err.message)
    } finally {
      setInfoLoading(false)
    }
  }, [])

  // Initial load
  useEffect(() => { fetchInfo() }, [fetchInfo])

  // Refresh on tab focus
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === 'visible') fetchInfo()
    }
    document.addEventListener('visibilitychange', onVisible)
    return () => document.removeEventListener('visibilitychange', onVisible)
  }, [fetchInfo])

  // Poll build status when a job is active
  useEffect(() => {
    if (!buildJobId) return

    const poll = async () => {
      try {
        const data = await get(`/api/gardenparty/status?jobId=${buildJobId}`)
        setBuildStatus(data)
        if (['SUCCEED', 'FAILED', 'CANCELLED'].includes(data.status)) {
          setBuildJobId(null) // stop polling
          fetchInfo() // refresh current info
        }
      } catch {
        // keep polling on transient errors
      }
    }

    poll() // immediate first poll
    const interval = setInterval(poll, 5_000)
    return () => clearInterval(interval)
  }, [buildJobId, fetchInfo])

  const handleUpdateSuccess = (result) => {
    if (result?.job_id) {
      setBuildJobId(result.job_id)
      setBuildStatus({ status: 'PENDING', steps: [] })
    }
    fetchInfo()
  }

  const isBuilding = buildStatus && !['SUCCEED', 'FAILED', 'CANCELLED'].includes(buildStatus.status)

  return (
    <div className="rounded-lg border border-gray-200 bg-white p-4 space-y-3">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2">
          <Gamepad2 className="w-4 h-4 text-gray-500" />
          <div>
            <h3 className="text-sm font-semibold text-gray-900">Garden Party — Discord Redirect</h3>
            <p className="text-xs text-gray-500">Manage the GardenParty sceneID for Discord integration</p>
          </div>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={fetchInfo}
          disabled={infoLoading}
          className="flex items-center gap-1.5"
        >
          <RefreshCw className={`w-3.5 h-3.5 ${infoLoading ? 'animate-spin' : ''}`} />
          Refresh
        </Button>
      </div>

      {infoError && (
        <p className="text-sm text-red-600">{infoError}</p>
      )}

      {infoLoading && !info && (
        <div className="space-y-2">
          <div className="h-4 bg-gray-100 rounded w-64 animate-pulse" />
          <div className="h-4 bg-gray-100 rounded w-48 animate-pulse" />
        </div>
      )}

      {info && (
        <div className="flex items-start justify-between gap-4">
          <div className="bg-gray-50 rounded-md p-3 flex-1 space-y-1.5 text-sm">
            <div className="flex items-center gap-2">
              <span className="text-gray-500 text-xs w-16">Scene ID</span>
              <span className="font-mono text-gray-900 text-xs">{info.scene_id}</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-gray-500 text-xs w-16">Backend</span>
              <span className="text-gray-900 text-xs">{info.backend}</span>
            </div>
            <div className="flex items-center gap-2">
              <span className="text-gray-500 text-xs w-16">URL</span>
              <a
                href={info.scene_url}
                target="_blank"
                rel="noopener noreferrer"
                className="text-blue-600 hover:underline text-xs flex items-center gap-1 truncate"
              >
                {info.scene_url}
                <ExternalLink className="w-3 h-3 shrink-0" />
              </a>
            </div>
          </div>

          <Button
            size="sm"
            className="h-8 text-xs px-3 shrink-0"
            onClick={() => setModalOpen(true)}
            disabled={isBuilding}
          >
            Update Scene
          </Button>
        </div>
      )}

      {/* Build status */}
      {buildStatus && (
        <div className="flex items-center gap-2 pt-1">
          <span className="text-xs text-gray-500">Amplify Build:</span>
          {isBuilding && (
            <>
              <span className="relative flex h-2.5 w-2.5">
                <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-blue-400 opacity-75" />
                <span className="relative inline-flex rounded-full h-2.5 w-2.5 bg-blue-500" />
              </span>
              <span className="text-xs text-gray-600 font-medium">
                {buildStatus.status === 'PENDING' ? 'Pending...' : 'Building...'}
              </span>
            </>
          )}
          {buildStatus.status === 'SUCCEED' && (
            <>
              <CheckCircle className="w-3.5 h-3.5 text-green-500" />
              <span className="text-xs text-gray-700 font-medium">Deployed</span>
              {buildStatus.ended_at && (
                <span className="text-xs text-gray-400">{timeAgo(buildStatus.ended_at)}</span>
              )}
            </>
          )}
          {(buildStatus.status === 'FAILED' || buildStatus.status === 'CANCELLED') && (
            <>
              <XCircle className="w-3.5 h-3.5 text-red-500" />
              <span className="text-xs text-red-700 font-medium">
                {buildStatus.status === 'FAILED' ? 'Failed' : 'Cancelled'}
              </span>
            </>
          )}
          {buildStatus.steps && buildStatus.steps.length > 0 && (
            <BuildSteps steps={buildStatus.steps} />
          )}
        </div>
      )}

      {/* Modal */}
      {modalOpen && (
        <GardenPartyModal
          open={true}
          onClose={() => setModalOpen(false)}
          currentSceneID={info?.scene_id}
          onSuccess={handleUpdateSuccess}
        />
      )}
    </div>
  )
}
