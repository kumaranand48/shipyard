import React from 'react'
import { AlertTriangle } from 'lucide-react'
import { Tooltip, TooltipContent, TooltipTrigger, TooltipProvider } from './ui/tooltip'

export default function DriftWarning({ warnings = [] }) {
  if (!warnings || warnings.length === 0) return null

  return (
    <TooltipProvider>
      <Tooltip>
        <TooltipTrigger asChild>
          <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded bg-amber-50 border border-amber-200 cursor-help">
            <AlertTriangle className="w-3.5 h-3.5 text-amber-500" />
            <span className="text-xs text-amber-700 font-medium">Drift</span>
          </span>
        </TooltipTrigger>
        <TooltipContent className="max-w-xs">
          <ul className="space-y-1">
            {warnings.map((w, i) => (
              <li key={i} className="text-xs">
                <span className="font-mono">{w.head}</span> is{' '}
                <span className="font-semibold">{w.ahead} commit{w.ahead !== 1 ? 's' : ''}</span>{' '}
                ahead of <span className="font-mono">{w.base}</span>
              </li>
            ))}
          </ul>
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  )
}
