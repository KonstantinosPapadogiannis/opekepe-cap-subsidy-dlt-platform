import { useEffect } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { useAuthStore } from '../store/auth'
import { MOCK_MODE, TOKEN_KEY } from '../api/client'
import { KC_ENABLED, keycloak } from '../api/keycloak'
import { parseSSEChunk } from './sseParse'

const RECONNECT_BASE_MS = 1_000
const RECONNECT_MAX_MS = 15_000
const INVALIDATE_DEBOUNCE_MS = 300

/**
 * Opens a live (Server-Sent Events) connection to this org's own backend and
 * refreshes the React Query cache whenever a chaincode event arrives, so an
 * already-open staff dashboard updates without a manual reload. This is
 * purely a background cache refresh — it renders nothing and shows no toast,
 * badge, or banner of its own. Existing polling (refetchInterval) elsewhere
 * is untouched and remains the fallback if this stream can't connect.
 */
export function useLiveUpdates() {
  const queryClient = useQueryClient()
  const isAuthenticated = useAuthStore((s) => s.isAuthenticated)

  useEffect(() => {
    if (MOCK_MODE || !isAuthenticated) return

    let stopped = false
    let reconnectDelay = RECONNECT_BASE_MS
    let debounceTimer: ReturnType<typeof setTimeout> | undefined
    let reconnectTimer: ReturnType<typeof setTimeout> | undefined
    let controller = new AbortController()

    function scheduleInvalidate() {
      clearTimeout(debounceTimer)
      debounceTimer = setTimeout(() => queryClient.invalidateQueries(), INVALIDATE_DEBOUNCE_MS)
    }

    function scheduleReconnect() {
      reconnectTimer = setTimeout(connect, reconnectDelay)
      reconnectDelay = Math.min(reconnectDelay * 2, RECONNECT_MAX_MS)
    }

    // Same token-resolution logic as api/client.ts's request interceptor: real
    // mode reads the live Keycloak token (refreshing if near expiry), mock mode
    // reads the token this portal itself wrote to localStorage on login.
    async function resolveToken(): Promise<string | null> {
      if (!KC_ENABLED) return localStorage.getItem(TOKEN_KEY)
      try {
        await keycloak.updateToken(30)
      } catch {
        /* refresh failed — fall through with whatever token (if any) survives */
      }
      return keycloak.token ?? null
    }

    async function connect() {
      if (stopped) return
      const token = await resolveToken()
      if (stopped) return
      if (!token) {
        scheduleReconnect()
        return
      }

      controller = new AbortController()
      try {
        const response = await fetch('/api/events', {
          headers: { Authorization: `Bearer ${token}` },
          signal: controller.signal,
        })
        if (!response.ok || !response.body) {
          throw new Error(`SSE connect failed: ${response.status}`)
        }

        reconnectDelay = RECONNECT_BASE_MS
        const reader = response.body.getReader()
        const decoder = new TextDecoder()
        let buffer = ''

        while (!stopped) {
          const { value, done } = await reader.read()
          if (done) break
          const parsed = parseSSEChunk(buffer, decoder.decode(value, { stream: true }))
          buffer = parsed.buffer
          if (parsed.frames.length > 0) scheduleInvalidate()
        }
      } catch {
        /* aborted (unmount/logout) or the connection dropped — reconnect below */
      }
      if (!stopped) scheduleReconnect()
    }

    connect()

    return () => {
      stopped = true
      controller.abort()
      clearTimeout(debounceTimer)
      clearTimeout(reconnectTimer)
    }
  }, [isAuthenticated, queryClient])
}
