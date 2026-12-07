// @vitest-environment jsdom

import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import {
  AnyTTYApiAccessRemote,
  AnyTTYApiApplication,
  AnyTTYRemoteAuth,
  type MachineWorkspaceConnector,
  type ProtoClientSession,
} from '@anytty/ui'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { AssistHostOverlay } from './AssistHostOverlay'

type CommandEnvelope = AnyTTYApiApplication.CommandEnvelope

function commandResult(
  resultCase: string,
  value: unknown,
): AnyTTYApiApplication.ResultEnvelope {
  return { result: { case: resultCase, value } } as unknown as AnyTTYApiApplication.ResultEnvelope
}

class FakeAssistSession {
  readonly executed: CommandEnvelope[] = []
  pending: AnyTTYApiAccessRemote.AssistConsentRequestView[]
  sessions: AnyTTYApiAccessRemote.ActiveRemoteSession[]

  constructor(options: {
    pending?: AnyTTYApiAccessRemote.AssistConsentRequestView[]
    sessions?: AnyTTYApiAccessRemote.ActiveRemoteSession[]
  } = {}) {
    this.pending = options.pending ?? []
    this.sessions = options.sessions ?? []
  }

  isAlive() {
    return true
  }

  async close() {}

  async execute(command: CommandEnvelope): Promise<AnyTTYApiApplication.ResultEnvelope> {
    this.executed.push(command)
    switch (command.command.case) {
      case 'assistConsentList':
        return commandResult('assistConsentList', {
          requests: this.pending,
        })
      case 'activeSessionList':
        return commandResult('activeSessionList', {
          sessions: this.sessions,
        })
      case 'assistConsentDecide': {
        const requestId = command.command.value.requestId
        this.pending = this.pending.filter((item) => item.requestId !== requestId)
        return commandResult('assistConsentDecide', { accepted: true })
      }
      case 'activeSessionSetViewOnly': {
        const sessionId = command.command.value.sessionId
        const viewOnly = command.command.value.viewOnly
        this.sessions = this.sessions.map((item) =>
          item.sessionId === sessionId
            ? {
                ...item,
                effectiveLevel: viewOnly
                  ? AnyTTYRemoteAuth.AccessLevel.VIEW_ONLY
                  : AnyTTYRemoteAuth.AccessLevel.FULL,
              }
            : item,
        )
        return commandResult('activeSessionSetViewOnly', {
          session: this.sessions.find((item) => item.sessionId === sessionId),
        })
      }
      case 'activeSessionKick': {
        const sessionId = command.command.value.sessionId
        this.sessions = this.sessions.filter((item) => item.sessionId !== sessionId)
        return commandResult('activeSessionKick', { revoked: true })
      }
      case 'assistCodeCreate':
        return commandResult('assistCodeCreate', {
          assistCode: '842-917-304',
          lanPin: '482913',
          expiresAtUnixNano: BigInt(Date.now() + 300_000) * 1_000_000n,
        })
      case 'assistCodeCancel':
        return commandResult('assistCodeCancel', {})
      default:
        throw new Error(`unexpected command ${String(command.command.case)}`)
    }
  }
}

function connectorFor(session: FakeAssistSession): Pick<MachineWorkspaceConnector, 'connect'> {
  return {
    connect: vi.fn(async () => session as unknown as ProtoClientSession),
  } as unknown as Pick<MachineWorkspaceConnector, 'connect'>
}

function consent(overrides: Partial<AnyTTYApiAccessRemote.AssistConsentRequestView> = {}) {
  return {
    requestId: 'request-1',
    assistCode: '842-917-304',
    clientLabel: 'Pixel phone',
    subjectKeyFingerprint: 'sha-256:client',
    requestedLevel: AnyTTYRemoteAuth.AccessLevel.FULL,
    expiresAtUnixNano: BigInt(Date.now() + 60_000) * 1_000_000n,
    ...overrides,
  } as AnyTTYApiAccessRemote.AssistConsentRequestView
}

function activeSession(overrides: Partial<AnyTTYApiAccessRemote.ActiveRemoteSession> = {}) {
  return {
    sessionId: 'session-1',
    grantId: 'grant-1',
    clientLabel: 'Pixel phone',
    accessLabel: 'Assist',
    effectiveLevel: AnyTTYRemoteAuth.AccessLevel.FULL,
    grantMode: AnyTTYRemoteAuth.GrantMode.EPHEMERAL,
    origin: AnyTTYRemoteAuth.GrantOrigin.ASSIST_CODE,
    connectedAtUnixNano: BigInt(Date.now()) * 1_000_000n,
    expiresAtUnixNano: BigInt(Date.now() + 600_000) * 1_000_000n,
    desktopActive: true,
    ...overrides,
  } as AnyTTYApiAccessRemote.ActiveRemoteSession
}

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

describe('AssistHostOverlay', () => {
  it('shows a consent dialog and can approve view-only access', async () => {
    const user = userEvent.setup()
    const session = new FakeAssistSession({ pending: [consent()] })
    render(
      <AssistHostOverlay
        connector={connectorFor(session)}
        machineName="Studio"
        pollIntervalMs={20}
      />,
    )

    expect(await screen.findByTestId('assist-consent-dialog')).toBeTruthy()
    expect(screen.getByText('Allow remote assistance?')).toBeTruthy()
    await user.click(screen.getByTestId('assist-consent-view-only'))

    await waitFor(() => {
      expect(session.executed.some((item) => item.command.case === 'assistConsentDecide')).toBe(
        true,
      )
    })
    const decision = session.executed.find(
      (item) => item.command.case === 'assistConsentDecide',
    )
    expect(decision?.command.case).toBe('assistConsentDecide')
    if (decision?.command.case === 'assistConsentDecide') {
      expect(decision.command.value.allow).toBe(true)
      expect(decision.command.value.grantedLevel).toBe(
        AnyTTYRemoteAuth.AccessLevel.VIEW_ONLY,
      )
    }
    await waitFor(() => expect(screen.queryByTestId('assist-consent-dialog')).toBeNull())
  })

  it('pauses, resumes, and revokes an active remote session', async () => {
    const user = userEvent.setup()
    const session = new FakeAssistSession({ sessions: [activeSession()] })
    render(
      <AssistHostOverlay
        connector={connectorFor(session)}
        machineName="Studio"
        pollIntervalMs={20}
      />,
    )

    expect(await screen.findByTestId('assist-active-bar')).toBeTruthy()
    await user.click(screen.getByTestId('assist-pause-session-1'))
    await waitFor(() => {
      const command = session.executed.find(
        (item) => item.command.case === 'activeSessionSetViewOnly',
      )
      expect(command?.command.case).toBe('activeSessionSetViewOnly')
      if (command?.command.case === 'activeSessionSetViewOnly') {
        expect(command.command.value.viewOnly).toBe(true)
      }
    })

    expect(await screen.findByText('Resume control')).toBeTruthy()
    await user.click(screen.getByTestId('assist-kick-session-1'))
    await waitFor(() => {
      const command = session.executed.find(
        (item) => item.command.case === 'activeSessionKick',
      )
      expect(command?.command.case).toBe('activeSessionKick')
      if (command?.command.case === 'activeSessionKick') {
        expect(command.command.value.revokeGrant).toBe(true)
      }
      expect(screen.queryByTestId('assist-active-bar')).toBeNull()
    })
  })

  it('uses the local Ctrl+Alt+Esc escape hatch to revoke every active session', async () => {
    const session = new FakeAssistSession({
      sessions: [activeSession(), activeSession({ sessionId: 'session-2' })],
    })
    render(
      <AssistHostOverlay
        connector={connectorFor(session)}
        machineName="Studio"
        pollIntervalMs={20}
      />,
    )

    expect(await screen.findByTestId('assist-active-bar')).toBeTruthy()
    fireEvent.keyDown(window, { key: 'Escape', code: 'Escape', ctrlKey: true, altKey: true })

    await waitFor(() => {
      const kicks = session.executed.filter(
        (item) => item.command.case === 'activeSessionKick',
      )
      expect(kicks).toHaveLength(2)
      for (const kick of kicks) {
        if (kick.command.case === 'activeSessionKick') {
          expect(kick.command.value.revokeGrant).toBe(true)
        }
      }
      expect(screen.queryByTestId('assist-active-bar')).toBeNull()
    })
    expect(screen.getByRole('status').textContent).toMatch(/disconnected and revoked 2/i)
  })

  it('generates a one-time code without any login surface', async () => {
    const user = userEvent.setup()
    const session = new FakeAssistSession()
    render(
      <AssistHostOverlay
        connector={connectorFor(session)}
        machineName="Studio"
        pollIntervalMs={20}
      />,
    )

    await user.click(screen.getByTestId('assist-host-launcher'))
    const generate = await screen.findByTestId('assist-generate-code')
    await waitFor(() => expect(generate.hasAttribute('disabled')).toBe(false))
    await user.click(generate)

    expect((await screen.findByTestId('assist-code')).textContent).toContain('842-917-304')
    expect(screen.queryByRole('button', { name: /sign in|log in|login/i })).toBeNull()
    expect(screen.queryByLabelText(/sign in|log in|login/i)).toBeNull()
  })
})
