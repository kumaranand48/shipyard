/**
 * API client — thin fetch wrapper.
 * All requests include credentials (session cookie).
 * On 401, redirects to /auth/google.
 */

const BASE_URL = ''

async function request(method, path, body) {
  const options = {
    method,
    credentials: 'include',
    headers: {},
  }

  if (body !== undefined) {
    options.headers['Content-Type'] = 'application/json'
    options.body = JSON.stringify(body)
  }

  const response = await fetch(BASE_URL + path, options)

  if (response.status === 401) {
    window.location.href = '/auth/google'
    throw new Error('Redirecting to login')
  }

  if (!response.ok) {
    const text = await response.text()
    let message = `HTTP ${response.status}`
    try {
      const json = JSON.parse(text)
      message = json.error || json.message || message
    } catch {
      message = text || message
    }
    throw new Error(message)
  }

  // Return null for empty responses (e.g. 204)
  if (response.status === 204 || response.headers.get('content-length') === '0') {
    return null
  }

  return response.json()
}

export const get = (path) => request('GET', path)
export const post = (path, body) => request('POST', path, body)
export const del = (path) => request('DELETE', path)

export default { get, post, del }
