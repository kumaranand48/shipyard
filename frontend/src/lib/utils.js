import { clsx } from 'clsx'
import { twMerge } from 'tailwind-merge'

export function cn(...inputs) {
  return twMerge(clsx(inputs))
}

/**
 * Format a date as a relative time string (e.g. "2 hours ago").
 */
export function formatRelativeTime(date) {
  const now = new Date()
  const d = typeof date === 'string' ? new Date(date) : date
  const diffMs = now - d
  const diffSec = Math.floor(diffMs / 1000)

  if (diffSec < 60) return `${diffSec}s ago`
  const diffMin = Math.floor(diffSec / 60)
  if (diffMin < 60) return `${diffMin}m ago`
  const diffHour = Math.floor(diffMin / 60)
  if (diffHour < 24) return `${diffHour}h ago`
  const diffDay = Math.floor(diffHour / 24)
  if (diffDay < 30) return `${diffDay}d ago`
  const diffMonth = Math.floor(diffDay / 30)
  if (diffMonth < 12) return `${diffMonth}mo ago`
  return `${Math.floor(diffMonth / 12)}y ago`
}

/**
 * Shorten a commit SHA to 7 characters.
 */
export function shortSHA(sha) {
  if (!sha) return ''
  return sha.substring(0, 7)
}

/**
 * Extract ticket IDs from a string using a configurable pattern.
 * Falls back to matching common patterns like PROJ-123.
 */
export function extractTickets(text) {
  if (!text) return []
  // Match common project-ticket patterns (e.g. JIRA-123, DOT-456, PROJ-789)
  const matches = text.match(/[A-Z]+-\d+/g)
  return matches ? [...new Set(matches)] : []
}
