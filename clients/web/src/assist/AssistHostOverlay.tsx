import { useCallback, useEffect, useRef, useState } from 'react'
import { Monitor, ShieldCheck, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import {
  AnyTTYRemoteAuth,
  type MachineWorkspaceConnector,
  type ProtoClientSession,
} from '@anytty/ui'

import {
  assistErrorMessage,
  cancelAssistCode,
  createAssistCode,
  decideAssistConsent,
  isEmergencyStopHotkey,
  kickActiveSession,
  listActiveSessions,
  listAssistConsent,
  setActiveSessionViewOnly,
  type AssistActiveSessionView,
  type AssistCodeView,
  type AssistConsentView,
} from './assistHost'

const DEFAULT_POLL_INTERVAL_MS = 1_500
const ASSIST_CODE_TTL_SECONDS = 300n

type BusyAction = 'generate' | 'cancel' | 'consent' | 'pause' | 'kick' | 'emergency' | null

export interface AssistHostOverlayProps {
  connector: Pick<MachineWorkspaceConnector, 'connect'>
  machineName: string
  pollIntervalMs?: number
}

function levelLabel(
  level: AnyTTYRemoteAuth.AccessLevel,
  text: (key: string) => string,
): string {
  return level === AnyTTYRemoteAuth.AccessLevel.VIEW_ONLY
    ? text('assist.viewOnly')
    : text('assist.full')
}

function expiryTime(expiresAtUnixNano: bigint): string {
  if (expiresAtUnixNano <= 0n) return ''
  return new Date(Number(expiresAtUnixNano / 1_000_000n)).toLocaleTimeString([], {
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function AssistHostOverlay({
  connector,
  machineName,
  pollIntervalMs = DEFAULT_POLL_INTERVAL_MS,
}: AssistHostOverlayProps) {
  const { t } = useTranslation()
  const [panelOpen, setPanelOpen] = useState(false)
  const [maxLevel, setMaxLevel] = useState<AnyTTYRemoteAuth.AccessLevel>(
    AnyTTYRemoteAuth.AccessLevel.FULL,
  )
  const [issued, setIssued] = useState<AssistCodeView | null>(null)
  const [pending, setPending] = useState<AssistConsentView[]>([])
  const [sessions, setSessions] = useState<AssistActiveSessionView[]>([])
  const [paused, setPaused] = useState<Set<string>>(() => new Set())
  const [busy, setBusy] = useState<BusyAction>(null)
  const [controlState, setControlState] = useState<'connecting' | 'ready' | 'unavailable'>(
    'connecting',
  )
  const [error, setError] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const sessionRef = useRef<ProtoClientSession | null>(null)
  const sessionsRef = useRef<AssistActiveSessionView[]>([])

  useEffect(() => {
    sessionsRef.current = sessions
  }, [sessions])

  useEffect(() => {
    if (!notice) return
    const timer = setTimeout(() => setNotice(null), 4_000)
    return () => clearTimeout(timer)
  }, [notice])

  const refresh = useCallback(async (session: ProtoClientSession) => {
    if (!session.isAlive()) return
    const [nextPending, nextSessions] = await Promise.all([
      listAssistConsent(session),
      listActiveSessions(session),
    ])
    setPending(nextPending)
    setSessions(nextSessions)
    setPaused((current) => {
      const live = new Set(nextSessions.map((item) => item.sessionId))
      const next = new Set<string>()
      for (const id of current) {
        if (live.has(id)) next.add(id)
      }
      return next
    })
  }, [])

  const ensureSession = useCallback(async (): Promise<ProtoClientSession> => {
    const current = sessionRef.current
    if (current?.isAlive()) return current
    const session = await connector.connect({ machineId: 'local' })
    if (!session.isAlive()) {
      await session.close()
      throw new Error(t('assist.controlUnavailable'))
    }
    sessionRef.current = session
    setControlState('ready')
    return session
  }, [connector, t])

  useEffect(() => {
    let cancelled = false
    let connecting = false
    let active: ProtoClientSession | null = null

    const connect = async () => {
      if (cancelled || connecting) return
      connecting = true
      try {
        const session = await connector.connect({ machineId: 'local' })
        if (cancelled) {
          await session.close()
          return
        }
        active = session
        sessionRef.current = session
        setControlState('ready')
        setError(null)
        await refresh(session)
      } catch (connectError) {
        if (!cancelled) {
          setControlState('unavailable')
          setError(assistErrorMessage(connectError))
        }
      } finally {
        connecting = false
      }
    }

    const poll = async () => {
      if (cancelled) return
      const session = active ?? sessionRef.current
      if (!session || !session.isAlive()) {
        await connect()
        return
      }
      try {
        await refresh(session)
      } catch (pollError) {
        if (!cancelled) setError(assistErrorMessage(pollError))
      }
    }

    void connect()
    const timer = setInterval(() => void poll(), pollIntervalMs)
    return () => {
      cancelled = true
      clearInterval(timer)
      const current = sessionRef.current
      sessionRef.current = null
      if (current) void current.close().catch(() => {})
    }
  }, [connector, pollIntervalMs, refresh])

  const run = useCallback(
    async (work: (session: ProtoClientSession) => Promise<void>): Promise<boolean> => {
      try {
        setError(null)
        const session = await ensureSession()
        await work(session)
        await refresh(session)
        return true
      } catch (runError) {
        setError(assistErrorMessage(runError))
        return false
      }
    },
    [ensureSession, refresh],
  )

  const generateCode = async () => {
    if (busy) return
    setBusy('generate')
    setError(null)
    try {
      const session = await ensureSession()
      const code = await createAssistCode(session, ASSIST_CODE_TTL_SECONDS, maxLevel)
      setIssued(code)
      await refresh(session)
    } catch (generateError) {
      setError(assistErrorMessage(generateError))
    } finally {
      setBusy(null)
    }
  }

  const cancelCode = async () => {
    if (!issued || busy) return
    setBusy('cancel')
    const code = issued.code
    try {
      const ok = await run(async (session) => {
        await cancelAssistCode(session, code)
      })
      if (ok) setIssued(null)
    } finally {
      setBusy(null)
    }
  }

  const decideConsent = async (
    request: AssistConsentView,
    allow: boolean,
    grantedLevel: AnyTTYRemoteAuth.AccessLevel,
  ) => {
    if (busy) return
    setBusy('consent')
    try {
      const ok = await run(async (session) => {
        await decideAssistConsent(session, request.requestId, allow, grantedLevel)
      })
      if (ok) {
        setPending((current) => current.filter((item) => item.requestId !== request.requestId))
      }
    } finally {
      setBusy(null)
    }
  }

  const toggleViewOnly = async (item: AssistActiveSessionView) => {
    if (busy) return
    const pausedByHost = paused.has(item.sessionId)
    if (!pausedByHost && item.effectiveLevel === AnyTTYRemoteAuth.AccessLevel.VIEW_ONLY) return
    const nextViewOnly = !pausedByHost
    setBusy('pause')
    try {
      const ok = await run(async (session) => {
        await setActiveSessionViewOnly(session, item.sessionId, nextViewOnly)
      })
      if (ok) {
        setPaused((current) => {
          const next = new Set(current)
          if (nextViewOnly) next.add(item.sessionId)
          else next.delete(item.sessionId)
          return next
        })
      }
    } finally {
      setBusy(null)
    }
  }

  const kickSession = async (item: AssistActiveSessionView) => {
    if (busy && busy !== 'emergency') return
    setBusy('kick')
    try {
      const ok = await run(async (session) => {
        await kickActiveSession(session, item.sessionId, true)
      })
      if (ok) {
        setPaused((current) => {
          const next = new Set(current)
          next.delete(item.sessionId)
          return next
        })
        setNotice(t('assist.sessionDisconnected', { client: item.clientLabel || t('assist.remoteClient') }))
      }
    } finally {
      setBusy(null)
    }
  }

  const emergencyStop = useCallback(async () => {
    const currentSessions = sessionsRef.current
    if (currentSessions.length === 0) {
      setNotice(t('assist.noSessions'))
      return
    }
    if (busy === 'emergency') return
    setBusy('emergency')
    setError(null)
    try {
      const session = await ensureSession()
      const results = await Promise.allSettled(
        currentSessions.map((item) => kickActiveSession(session, item.sessionId, true)),
      )
      const failure = results.find(
        (result): result is PromiseRejectedResult => result.status === 'rejected',
      )
      if (failure) throw failure.reason
      setPaused(new Set())
      await refresh(session)
      setNotice(t('assist.emergencyStopped', { count: currentSessions.length }))
    } catch (stopError) {
      setError(assistErrorMessage(stopError))
    } finally {
      setBusy(null)
    }
  }, [busy, ensureSession, refresh, t])

  useEffect(() => {
    const listener = (event: KeyboardEvent) => {
      if (!isEmergencyStopHotkey(event)) return
      event.preventDefault()
      event.stopPropagation()
      void emergencyStop()
    }
    window.addEventListener('keydown', listener, true)
    return () => window.removeEventListener('keydown', listener, true)
  }, [emergencyStop])

  const openPanel = () => {
    setPanelOpen((open) => !open)
    setError(null)
  }

  const copyCode = async () => {
    if (!issued) return
    try {
      await navigator.clipboard.writeText(issued.code)
      setNotice(t('assist.copied'))
    } catch (copyError) {
      setError(assistErrorMessage(copyError))
    }
  }

  const request = pending[0]
  const requestedFull = request?.requestedLevel === AnyTTYRemoteAuth.AccessLevel.FULL

  return (
    <>
      {sessions.length > 0 ? (
        <section
          data-testid="assist-active-bar"
          aria-label={t('assist.active')}
          className="fixed left-1/2 top-3 z-50 w-[min(56rem,calc(100vw-2rem))] -translate-x-1/2 rounded-lg border border-[var(--anytty-app-line)] bg-[var(--anytty-app-surface)] px-3 py-2 text-[var(--anytty-app-text)] shadow-xl"
        >
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span className="inline-flex items-center gap-1.5 text-xs font-semibold">
              <ShieldCheck aria-hidden="true" size={15} />
              {t('assist.activeCount', { count: sessions.length })}
            </span>
            <span className="text-[11px] text-[var(--anytty-app-muted)]">{t('assist.hotkey')}</span>
          </div>
          <div className="mt-1 divide-y divide-[var(--anytty-app-line)]">
            {sessions.map((item) => {
              const pausedByHost = paused.has(item.sessionId)
              const viewOnly =
                pausedByHost || item.effectiveLevel === AnyTTYRemoteAuth.AccessLevel.VIEW_ONLY
              return (
                <div
                  key={item.sessionId}
                  data-testid={`assist-session-${item.sessionId}`}
                  className="flex flex-wrap items-center gap-2 py-1.5 text-xs"
                >
                  <span className="min-w-0 flex-1 truncate font-medium">
                    {item.clientLabel || t('assist.remoteClient')}
                  </span>
                  <span className="rounded bg-[var(--anytty-app-bg)] px-1.5 py-0.5 text-[11px] text-[var(--anytty-app-muted)]">
                    {levelLabel(viewOnly ? AnyTTYRemoteAuth.AccessLevel.VIEW_ONLY : item.effectiveLevel, t)}
                  </span>
                  {viewOnly && !pausedByHost ? null : (
                    <button
                      type="button"
                      data-testid={`assist-pause-${item.sessionId}`}
                      className="rounded border border-[var(--anytty-app-line)] px-2 py-1 font-medium hover:bg-[var(--anytty-app-bg)] disabled:opacity-50"
                      disabled={busy !== null}
                      onClick={() => void toggleViewOnly(item)}
                    >
                      {pausedByHost ? t('assist.resume') : t('assist.pause')}
                    </button>
                  )}
                  <button
                    type="button"
                    data-testid={`assist-kick-${item.sessionId}`}
                    className="rounded border border-red-500/50 px-2 py-1 font-medium text-red-600 hover:bg-red-500/10 disabled:opacity-50 dark:text-red-300"
                    disabled={busy !== null}
                    onClick={() => void kickSession(item)}
                  >
                    {t('assist.disconnect')}
                  </button>
                </div>
              )
            })}
          </div>
        </section>
      ) : null}

      {request ? (
        <div className="fixed inset-0 z-[70] flex items-center justify-center bg-black/50 p-4">
          <div
            role="alertdialog"
            aria-modal="true"
            aria-labelledby="assist-consent-title"
            aria-describedby="assist-consent-body"
            data-testid="assist-consent-dialog"
            className="w-full max-w-md rounded-xl border border-[var(--anytty-app-line)] bg-[var(--anytty-app-surface)] p-5 text-[var(--anytty-app-text)] shadow-2xl"
          >
            <div className="flex items-start gap-3">
              <span className="rounded-full bg-amber-500/15 p-2 text-amber-600 dark:text-amber-300">
                <ShieldCheck aria-hidden="true" size={22} />
              </span>
              <div className="min-w-0 flex-1">
                <h2 id="assist-consent-title" className="text-base font-semibold">
                  {t('assist.consentTitle')}
                </h2>
                <p id="assist-consent-body" className="mt-1 text-sm text-[var(--anytty-app-muted)]">
                  {t('assist.consentBody', {
                    client: request.clientLabel || t('assist.remoteClient'),
                    code: request.assistCode,
                  })}
                </p>
              </div>
            </div>
            <dl className="mt-4 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-xs">
              <dt className="text-[var(--anytty-app-muted)]">{t('assist.requestedLevelLabel')}</dt>
              <dd>{levelLabel(request.requestedLevel, t)}</dd>
              <dt className="text-[var(--anytty-app-muted)]">{t('assist.expiresLabel')}</dt>
              <dd>{expiryTime(request.expiresAtUnixNano)}</dd>
            </dl>
            <div className="mt-5 flex flex-wrap justify-end gap-2">
              <button
                type="button"
                data-testid="assist-consent-deny"
                className="rounded border border-[var(--anytty-app-line)] px-3 py-1.5 text-sm font-medium hover:bg-[var(--anytty-app-bg)] disabled:opacity-50"
                disabled={busy !== null}
                onClick={() =>
                  void decideConsent(request, false, AnyTTYRemoteAuth.AccessLevel.UNSPECIFIED)
                }
              >
                {t('assist.deny')}
              </button>
              <button
                type="button"
                data-testid="assist-consent-view-only"
                className="rounded border border-[var(--anytty-app-line)] px-3 py-1.5 text-sm font-medium hover:bg-[var(--anytty-app-bg)] disabled:opacity-50"
                disabled={busy !== null}
                onClick={() =>
                  void decideConsent(request, true, AnyTTYRemoteAuth.AccessLevel.VIEW_ONLY)
                }
              >
                {t('assist.allowViewOnly')}
              </button>
              {requestedFull ? (
                <button
                  type="button"
                  data-testid="assist-consent-allow"
                  className="rounded bg-[var(--anytty-app-accent)] px-3 py-1.5 text-sm font-semibold text-white hover:opacity-90 disabled:opacity-50"
                  disabled={busy !== null}
                  onClick={() =>
                    void decideConsent(request, true, AnyTTYRemoteAuth.AccessLevel.FULL)
                  }
                >
                  {t('assist.allowControl')}
                </button>
              ) : null}
            </div>
          </div>
        </div>
      ) : null}

      <button
        type="button"
        data-testid="assist-host-launcher"
        aria-expanded={panelOpen}
        onClick={openPanel}
        className="fixed bottom-4 right-4 z-40 inline-flex items-center gap-2 rounded-full border border-[var(--anytty-app-line)] bg-[var(--anytty-app-surface)] px-3 py-2 text-xs font-semibold text-[var(--anytty-app-text)] shadow-lg hover:bg-[var(--anytty-app-bg)]"
      >
        <Monitor aria-hidden="true" size={16} />
        {t('assist.launcher')}
        {pending.length > 0 ? (
          <span className="rounded-full bg-amber-500 px-1.5 py-0.5 text-[10px] text-white">
            {pending.length}
          </span>
        ) : null}
      </button>

      {panelOpen ? (
        <section
          data-testid="assist-host-panel"
          aria-labelledby="assist-panel-title"
          className="fixed bottom-16 right-4 z-40 w-[min(24rem,calc(100vw-2rem))] rounded-xl border border-[var(--anytty-app-line)] bg-[var(--anytty-app-surface)] p-4 text-[var(--anytty-app-text)] shadow-2xl"
        >
          <div className="flex items-start justify-between gap-3">
            <div>
              <h2 id="assist-panel-title" className="text-sm font-semibold">
                {t('assist.title')}
              </h2>
              <p className="mt-1 text-xs text-[var(--anytty-app-muted)]">
                {t('assist.description', { machine: machineName })}
              </p>
            </div>
            <button
              type="button"
              aria-label={t('assist.close')}
              className="rounded p-1 text-[var(--anytty-app-muted)] hover:bg-[var(--anytty-app-bg)]"
              onClick={() => setPanelOpen(false)}
            >
              <X aria-hidden="true" size={16} />
            </button>
          </div>

          {issued ? (
            <div className="mt-4">
              <div
                data-testid="assist-code"
                className="rounded-lg border border-[var(--anytty-app-line)] bg-[var(--anytty-app-bg)] px-3 py-3 text-center text-xl font-semibold tracking-[0.18em]"
              >
                {issued.code}
              </div>
              <p className="mt-2 text-xs text-[var(--anytty-app-muted)]">
                {t('assist.lanPin', { pin: issued.lanPin })}
              </p>
              <p className="text-xs text-[var(--anytty-app-muted)]">
                {t('assist.expires', { time: expiryTime(issued.expiresAtUnixNano) })}
              </p>
              <div className="mt-3 flex gap-2">
                <button
                  type="button"
                  className="flex-1 rounded border border-[var(--anytty-app-line)] px-2 py-1.5 text-xs font-medium hover:bg-[var(--anytty-app-bg)]"
                  onClick={() => void copyCode()}
                >
                  {t('assist.copy')}
                </button>
                <button
                  type="button"
                  data-testid="assist-cancel-code"
                  className="flex-1 rounded border border-[var(--anytty-app-line)] px-2 py-1.5 text-xs font-medium hover:bg-[var(--anytty-app-bg)] disabled:opacity-50"
                  disabled={busy !== null}
                  onClick={() => void cancelCode()}
                >
                  {t('assist.cancelCode')}
                </button>
              </div>
            </div>
          ) : (
            <div className="mt-4">
              <label className="text-xs font-medium" htmlFor="assist-max-level">
                {t('assist.level')}
              </label>
              <select
                id="assist-max-level"
                className="mt-1 w-full rounded border border-[var(--anytty-app-line)] bg-[var(--anytty-app-bg)] px-2 py-1.5 text-sm"
                value={maxLevel}
                disabled={busy !== null}
                onChange={(event) =>
                  setMaxLevel(Number(event.target.value) as AnyTTYRemoteAuth.AccessLevel)
                }
              >
                <option value={AnyTTYRemoteAuth.AccessLevel.FULL}>{t('assist.full')}</option>
                <option value={AnyTTYRemoteAuth.AccessLevel.VIEW_ONLY}>
                  {t('assist.viewOnly')}
                </option>
              </select>
              <button
                type="button"
                data-testid="assist-generate-code"
                className="mt-3 w-full rounded bg-[var(--anytty-app-accent)] px-3 py-2 text-sm font-semibold text-white hover:opacity-90 disabled:opacity-50"
                disabled={busy !== null || controlState !== 'ready'}
                onClick={() => void generateCode()}
              >
                {busy === 'generate' ? t('assist.generating') : t('assist.generate')}
              </button>
              {controlState !== 'ready' ? (
                <p className="mt-2 text-xs text-[var(--anytty-app-muted)]">
                  {t('assist.controlConnecting')}
                </p>
              ) : null}
            </div>
          )}

          {pending.length > 0 ? (
            <p className="mt-3 text-xs font-medium text-amber-600 dark:text-amber-300">
              {t('assist.pending', { count: pending.length })}
            </p>
          ) : null}
          {error ? (
            <p role="alert" className="mt-3 text-xs text-red-600 dark:text-red-300">
              {error}
            </p>
          ) : null}
          <p className="mt-3 text-[11px] leading-4 text-[var(--anytty-app-muted)]">
            {t('assist.emergencyHint')}
          </p>
        </section>
      ) : null}

      {notice ? (
        <div
          role="status"
          aria-live="polite"
          className="fixed bottom-4 left-4 z-[80] max-w-[min(28rem,calc(100vw-2rem))] rounded border border-[var(--anytty-app-line)] bg-[var(--anytty-app-surface)] px-3 py-2 text-xs text-[var(--anytty-app-text)] shadow-lg"
        >
          {notice}
        </div>
      ) : null}
    </>
  )
}
