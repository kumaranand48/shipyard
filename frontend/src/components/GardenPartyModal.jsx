import React, { useState, useMemo } from 'react'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from './ui/dialog'
import { Button } from './ui/button'
import { post } from '../api/client'

function parseSceneInput(input) {
  if (!input || !input.trim()) return { sceneID: '', backend: '', error: '' }
  const trimmed = input.trim()

  // Try URL parsing
  try {
    let url
    if (trimmed.startsWith('http://') || trimmed.startsWith('https://')) {
      url = new URL(trimmed)
    }
    if (url) {
      const sceneID = url.searchParams.get('sceneID')
      if (!sceneID) return { sceneID: '', backend: '', error: 'No sceneID found in URL' }
      const backend = url.hostname.includes('next.erth.ai') ? 'next.erth.ai' : 'erth.ai'
      return { sceneID, backend, error: '' }
    }
  } catch {}

  // Try sceneID=xxx format
  const match = trimmed.match(/sceneID=([a-fA-F0-9]+)/)
  if (match) return { sceneID: match[1], backend: 'erth.ai', error: '' }

  // Try raw hex ID (at least 16 chars of hex)
  if (/^[a-fA-F0-9]{16,}$/.test(trimmed)) {
    return { sceneID: trimmed, backend: 'erth.ai', error: '' }
  }

  return { sceneID: '', backend: '', error: 'Could not extract a sceneID from this input' }
}

export default function GardenPartyModal({ open, onClose, currentSceneID, onSuccess }) {
  const [input, setInput] = useState('')
  const [backendOverride, setBackendOverride] = useState(null)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState(null)

  const parsed = useMemo(() => parseSceneInput(input), [input])
  const backend = backendOverride || parsed.backend || 'erth.ai'
  const canSubmit = parsed.sceneID && !parsed.error && !submitting

  const handleSubmit = async () => {
    setSubmitting(true)
    setError(null)
    try {
      const result = await post('/api/gardenparty/update', {
        scene_id: parsed.sceneID,
        backend,
      })
      onSuccess?.(result)
      onClose()
    } catch (err) {
      setError(err.message)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
      <DialogContent className="max-w-lg">
        <DialogHeader>
          <DialogTitle>Update Garden Party Scene</DialogTitle>
        </DialogHeader>

        <div className="py-4 space-y-4">
          <div>
            <label className="text-sm font-medium text-gray-700 block mb-1">
              Paste a scene URL or ID
            </label>
            <input
              type="text"
              value={input}
              onChange={(e) => { setInput(e.target.value); setBackendOverride(null); setError(null) }}
              placeholder="https://erth.ai/view.html?sceneID=... or raw ID"
              className="w-full px-3 py-2 border border-gray-300 rounded-md text-sm focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500"
              autoFocus
            />
          </div>

          {parsed.error && input && (
            <p className="text-sm text-amber-600 flex items-center gap-1">
              <span>&#x26A0;</span> {parsed.error}
            </p>
          )}

          {parsed.sceneID && !parsed.error && (
            <div className="bg-gray-50 rounded-md p-3 space-y-2 text-sm">
              <div className="flex items-center justify-between">
                <span className="text-gray-500">Scene ID:</span>
                <span className="font-mono text-gray-900">{parsed.sceneID}</span>
              </div>
              <div className="flex items-center justify-between">
                <span className="text-gray-500">Backend:</span>
                <select
                  value={backend}
                  onChange={(e) => setBackendOverride(e.target.value)}
                  className="text-sm border border-gray-300 rounded px-2 py-0.5 bg-white"
                >
                  <option value="erth.ai">erth.ai</option>
                  <option value="next.erth.ai">next.erth.ai</option>
                </select>
              </div>
              {currentSceneID && currentSceneID !== parsed.sceneID && (
                <div className="pt-2 border-t border-gray-200">
                  <span className="text-gray-500">Current → New:</span>
                  <div className="font-mono text-xs mt-1">
                    <div className="text-gray-400">{currentSceneID}</div>
                    <div className="text-gray-900">→ {parsed.sceneID}</div>
                  </div>
                </div>
              )}
            </div>
          )}

          {parsed.sceneID && !parsed.error && (
            <div className="text-xs text-gray-500 space-y-0.5">
              <p>This will:</p>
              <ul className="list-disc list-inside space-y-0.5 ml-1">
                <li>Update StemProxy mapping</li>
                <li>Update Amplify REDIRECT_URL</li>
                <li>Trigger Amplify rebuild</li>
              </ul>
            </div>
          )}

          {error && (
            <p className="text-sm text-red-600">{error}</p>
          )}
        </div>

        <DialogFooter className="gap-2">
          <Button variant="outline" onClick={onClose} disabled={submitting}>
            Cancel
          </Button>
          <Button onClick={handleSubmit} disabled={!canSubmit}>
            {submitting ? (
              <span className="flex items-center gap-2">
                <span className="w-4 h-4 border-2 border-white border-t-transparent rounded-full animate-spin" />
                Updating...
              </span>
            ) : (
              'Update'
            )}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
