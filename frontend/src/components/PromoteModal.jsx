import React, { useState, useEffect } from 'react'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from './ui/dialog'
import { Button } from './ui/button'
import CommitDiff from './CommitDiff'
import { get, post } from '../api/client'

const STAGE_LABELS = {
  'dev-to-staging': { source: 'development', target: 'staging' },
  'staging-to-main': { source: 'staging', target: 'main' },
  'main-to-lts': { source: 'main', target: 'lts' },
}

export default function PromoteModal({ open, onClose, repo, stage, onSuccess }) {
  const [compare, setCompare] = useState(null)
  const [compareLoading, setCompareLoading] = useState(false)
  const [compareError, setCompareError] = useState(null)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState(null)

  const stageInfo = stage ? STAGE_LABELS[stage] : null

  useEffect(() => {
    if (!open || !repo || !stageInfo) return

    setCompare(null)
    setCompareError(null)
    setCompareLoading(true)

    get(`/api/repos/${repo.name}/compare/${stageInfo.target}...${stageInfo.source}`)
      .then((data) => {
        setCompare(data)
        setCompareLoading(false)
      })
      .catch((err) => {
        setCompareError(err.message)
        setCompareLoading(false)
      })
  }, [open, repo?.name, stage])

  const handleConfirm = async () => {
    setSubmitting(true)
    setError(null)
    try {
      const result = await post(`/api/repos/${repo.name}/promote`, { stage })
      onSuccess?.(result)
      onClose()
    } catch (err) {
      setError(err.message)
    } finally {
      setSubmitting(false)
    }
  }

  if (!repo || !stage || !stageInfo) return null

  return (
    <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
      <DialogContent className="max-w-2xl max-h-[80vh] flex flex-col">
        <DialogHeader>
          <DialogTitle>
            Promote {repo.label}: {stageInfo.source} → {stageInfo.target}
          </DialogTitle>
        </DialogHeader>

        <div className="flex-1 overflow-y-auto py-4 min-h-0">
          <p className="text-sm text-gray-600 mb-4">
            This will create a pull request from{' '}
            <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">{stageInfo.source}</span>{' '}
            into{' '}
            <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">{stageInfo.target}</span>.
          </p>

          <div className="mb-2">
            <h3 className="text-sm font-medium text-gray-700 mb-2">Changes to be promoted</h3>
            <CommitDiff compare={compare} loading={compareLoading} error={compareError} />
          </div>
        </div>

        {error && (
          <p className="text-sm text-red-600 mt-2 px-1">{error}</p>
        )}

        <DialogFooter className="mt-4 gap-2">
          <Button variant="outline" onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button onClick={handleConfirm} disabled={submitting || compareLoading}>
            {submitting ? (
              <span className="flex items-center gap-2">
                <span className="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin" />
                Creating PR...
              </span>
            ) : (
              'Create PR'
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
