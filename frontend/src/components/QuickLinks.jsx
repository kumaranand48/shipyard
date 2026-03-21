import React from 'react'
import { ExternalLink, Play, Globe } from 'lucide-react'
import { Tooltip, TooltipContent, TooltipTrigger, TooltipProvider } from './ui/tooltip'

export default function QuickLinks({ repo }) {
  if (!repo) return null

  const ghBase = `https://github.com/${repo.github_path}`
  const actionsURL = `${ghBase}/actions`
  const envURLs = repo.environment_urls || {}

  const links = [
    {
      href: ghBase,
      icon: ExternalLink,
      label: 'GitHub Repo',
    },
    {
      href: actionsURL,
      icon: Play,
      label: 'GitHub Actions',
    },
    envURLs.development && {
      href: envURLs.development,
      icon: Globe,
      label: 'Dev Environment',
    },
    envURLs.staging && {
      href: envURLs.staging,
      icon: Globe,
      label: 'Staging',
    },
    envURLs.main && {
      href: envURLs.main,
      icon: Globe,
      label: 'Next (Production)',
    },
    envURLs.lts && {
      href: envURLs.lts,
      icon: Globe,
      label: 'LTS',
    },
  ].filter(Boolean)

  return (
    <TooltipProvider>
      <div className="flex items-center gap-1">
        {links.map(({ href, icon: Icon, label }) => (
          <Tooltip key={label}>
            <TooltipTrigger asChild>
              <a
                href={href}
                target="_blank"
                rel="noopener noreferrer"
                className="p-1 rounded hover:bg-gray-100 text-gray-400 hover:text-gray-600 transition-colors"
              >
                <Icon className="w-3.5 h-3.5" />
              </a>
            </TooltipTrigger>
            <TooltipContent>{label}</TooltipContent>
          </Tooltip>
        ))}
      </div>
    </TooltipProvider>
  )
}
