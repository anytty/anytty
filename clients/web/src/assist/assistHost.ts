import { create } from '@bufbuild/protobuf'
import {
  AnyTTYApiAccessRemote,
  AnyTTYApiApplication,
  AnyTTYRemoteAuth,
  type ProtoClientSession,
} from '@anytty/ui'

export type AssistCodeView = {
  code: string
  lanPin: string
  expiresAtUnixNano: bigint
}

export type AssistConsentView = AnyTTYApiAccessRemote.AssistConsentRequestView
export type AssistActiveSessionView = AnyTTYApiAccessRemote.ActiveRemoteSession

const commandEnvelope = (command: AnyTTYApiApplication.CommandEnvelope['command']) =>
  create(AnyTTYApiApplication.CommandEnvelopeSchema, { command })

async function execute(
  session: ProtoClientSession,
  command: AnyTTYApiApplication.CommandEnvelope['command'],
): Promise<AnyTTYApiApplication.ResultEnvelope> {
  const response = await session.execute(commandEnvelope(command))
  if (response.result.case === 'error') {
    throw new Error(response.result.value.message || 'remote assistance command failed')
  }
  return response
}

export async function createAssistCode(
  session: ProtoClientSession,
  ttlSeconds = 300n,
  maxLevel: AnyTTYRemoteAuth.AccessLevel = AnyTTYRemoteAuth.AccessLevel.FULL,
): Promise<AssistCodeView> {
  const response = await execute(session, {
    case: 'assistCodeCreate',
    value: create(AnyTTYApiAccessRemote.AssistCodeCreateCommandSchema, {
      ttlSeconds,
      maxLevel,
    }),
  })
  if (response.result.case !== 'assistCodeCreate') {
    throw new Error('assist code response is missing')
  }
  return {
    code: response.result.value.assistCode,
    lanPin: response.result.value.lanPin,
    expiresAtUnixNano: response.result.value.expiresAtUnixNano,
  }
}

export async function cancelAssistCode(
  session: ProtoClientSession,
  code: string,
): Promise<void> {
  const response = await execute(session, {
    case: 'assistCodeCancel',
    value: create(AnyTTYApiAccessRemote.AssistCodeCancelCommandSchema, {
      assistCode: code,
    }),
  })
  if (response.result.case !== 'assistCodeCancel') {
    throw new Error('assist code cancel response is missing')
  }
}

export async function listAssistConsent(
  session: ProtoClientSession,
): Promise<AssistConsentView[]> {
  const response = await execute(session, {
    case: 'assistConsentList',
    value: create(AnyTTYApiAccessRemote.AssistConsentListCommandSchema, {}),
  })
  if (response.result.case !== 'assistConsentList') {
    throw new Error('assist consent response is missing')
  }
  return response.result.value.requests
}

export async function decideAssistConsent(
  session: ProtoClientSession,
  requestId: string,
  allow: boolean,
  grantedLevel: AnyTTYRemoteAuth.AccessLevel,
): Promise<boolean> {
  const response = await execute(session, {
    case: 'assistConsentDecide',
    value: create(AnyTTYApiAccessRemote.AssistConsentDecideCommandSchema, {
      requestId,
      allow,
      grantedLevel,
    }),
  })
  if (response.result.case !== 'assistConsentDecide') {
    throw new Error('assist consent decision response is missing')
  }
  return response.result.value.accepted
}

export async function listActiveSessions(
  session: ProtoClientSession,
): Promise<AssistActiveSessionView[]> {
  const response = await execute(session, {
    case: 'activeSessionList',
    value: create(AnyTTYApiAccessRemote.ActiveSessionListCommandSchema, {}),
  })
  if (response.result.case !== 'activeSessionList') {
    throw new Error('active session response is missing')
  }
  return response.result.value.sessions
}

export async function setActiveSessionViewOnly(
  session: ProtoClientSession,
  sessionId: string,
  viewOnly: boolean,
): Promise<AssistActiveSessionView | undefined> {
  const response = await execute(session, {
    case: 'activeSessionSetViewOnly',
    value: create(AnyTTYApiAccessRemote.ActiveSessionSetViewOnlyCommandSchema, {
      sessionId,
      viewOnly,
    }),
  })
  if (response.result.case !== 'activeSessionSetViewOnly') {
    throw new Error('active session update response is missing')
  }
  return response.result.value.session
}

export async function kickActiveSession(
  session: ProtoClientSession,
  sessionId: string,
  revokeGrant = true,
): Promise<boolean> {
  const response = await execute(session, {
    case: 'activeSessionKick',
    value: create(AnyTTYApiAccessRemote.ActiveSessionKickCommandSchema, {
      sessionId,
      revokeGrant,
    }),
  })
  if (response.result.case !== 'activeSessionKick') {
    throw new Error('active session kick response is missing')
  }
  return response.result.value.revoked
}

export function isEmergencyStopHotkey(event: Pick<KeyboardEvent, 'ctrlKey' | 'altKey' | 'code' | 'key'>): boolean {
  return event.ctrlKey && event.altKey && (event.code === 'Escape' || event.key === 'Escape')
}

export function assistErrorMessage(error: unknown): string {
  if (error instanceof Error && error.message.trim() !== '') return error.message
  return 'remote assistance command failed'
}
