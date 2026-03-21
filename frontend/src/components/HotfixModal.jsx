import React, { useState, useEffect } from 'react'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from './ui/dialog'
import { Button } from './ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from './ui/select'
import { get, post } from '../api/client'

const TARGET_BRANCHES = ['staging', 'main', 'lts']

export default function HotfixModal({ open, onClose, repo, onSuccess }) {
  const [branches, setBranches] = useState([])
  const [branchesLoading, setBranchesLoading] = useState(false)
  const [sourceBranch, setSourceBranch] = useState('')
  const [targetBranch, setTargetBranch] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState(null)

  useEffect(() => {
    if (!open || !repo) return

    setSourceBranch('')
    setTargetBranch('')
    setError(null)
    setBranchesLoading(true)

    get(`/api/repos/${repo.name}/branches`)
      .then((data) => {
        // Filter to hotfix/feature branches (exclude release branches)
        const releaseBranches = new Set(['development', 'staging', 'main', 'lts'])
        const filtered = (data || []).filter((b) => !releaseBranches.has(b.name))
        setBranches(filtered)
        setBranchesLoading(false)
      })
      .catch((err) => {
        setBranches([])
        setBranchesLoading(false)
      })
  }, [open, repo?.name])

  const handleConfirm = async () => {
    if (!sourceBranch || !targetBranch) {
      setError('Please select both source and target branches.')
      return
    }
    setSubmitting(true)
    setError(null)
    try {
      const result = await post(`/api/repos/${repo.name}/hotfix`, {
        source_branch: sourceBranch,
        target_branch: targetBranch,
      })
      onSuccess?.(result)
      onClose()
    } catch (err) {
      setError(err.message)
    } finally {
      setSubmitting(false)
    }
  }

  if (!repo) return null

  const prPreview =
    sourceBranch && targetBranch
      ? `[Hotfix] ${repo.label} — ${sourceBranch} → ${targetBranch}`
      : null

  return (
    <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>Create Hotfix PR — {repo.label}</DialogTitle>
        </DialogHeader>

        <div className="space-y-4 py-2">
          <div className="space-y-1.5">
            <label className="text-sm font-medium text-gray-700">
              Target Branch
            </label>
            <Select value={targetBranch} onValueChange={setTargetBranch}>
              <SelectTrigger>
                <SelectValue placeholder="Select target branch..." />
              </SelectTrigger>
              <SelectContent>
                {TARGET_BRANCHES.map((b) => (
                  <SelectItem key={b} value={b}>
                    {b}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          <div className="space-y-1.5">
            <label className="text-sm font-medium text-gray-700">
              Source Branch (hotfix branch)
            </label>
            <Select value={sourceBranch} onValueChange={setSourceBranch} disabled={branchesLoading}>
              <SelectTrigger>
                <SelectValue
                  placeholder={
                    branchesLoading ? 'Loading branches...' : 'Select source branch...'
                  }
                />
              </SelectTrigger>
              <SelectContent>
                {branches.length === 0 && !branchesLoading && (
                  <div className="px-2 py-1.5 text-sm text-gray-500">No branches found</div>
                )}
                {branches.map((b) => (
                  <SelectItem key={b.name} value={b.name}>
                    {b.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <p className="text-xs text-gray-400">
              Only non-release branches are shown. Type the branch name directly if needed.
            </p>
          </div>

          {prPreview && (
            <div className="rounded-md bg-gray-50 border border-gray-200 px-3 py-2">
              <p className="text-xs text-gray-500 mb-0.5">PR Title Preview</p>
              <p className="text-sm font-mono text-gray-800">{prPreview}</p>
            </div>
          )}
        </div>

        {error && (
          <p className="text-sm text-red-600">{error}</p>
        )}

        <DialogFooter className="gap-2">
          <Button variant="outline" onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button
            onClick={handleConfirm}
            disabled={submitting || !sourceBranch || !targetBranch}
          >
            {submitting ? (
              <span className="flex items-center gap-2">
                <span className="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin" />
                Creating...
              </span>
            ) : (
              'Create Hotfix PR'
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
