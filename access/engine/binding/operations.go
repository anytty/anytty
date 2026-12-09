package binding

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/anytty/anytty/access/engine/endpoint"
	clientruntime "github.com/anytty/anytty/access/engine/runtime"
	apipb "github.com/anytty/anytty/proto/access/apipb"
	"github.com/anytty/anytty/proto/access/bindingpb"
	"google.golang.org/protobuf/proto"
)

// EngineCommand 解析 bindingpb.EngineCommand，并把命令路由到 engine-owned 异步 operation。
// C/JNI/WASM 只暴露这个通用 Proto 入口；业务命令类型不得继续扩张跨语言符号面。
func (engine *Engine) EngineCommand(payload []byte) (uint64, error) {
	if err := validatePayload(payload); err != nil {
		return 0, err
	}
	command := &bindingpb.EngineCommand{}
	if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(payload, command); err != nil {
		return 0, fmt.Errorf("decode engine command: %w", err)
	}
	switch value := command.GetCommand().(type) {
	case *bindingpb.EngineCommand_BrowserProxyListen:
		return engine.startBrowserProxyListen(value.BrowserProxyListen)
	case *bindingpb.EngineCommand_ImportPairing:
		encoded, err := proto.Marshal(value.ImportPairing)
		if err != nil {
			return 0, err
		}
		return engine.ImportPairing(encoded)
	case *bindingpb.EngineCommand_DeleteCredential:
		encoded, err := proto.Marshal(value.DeleteCredential)
		if err != nil {
			return 0, err
		}
		return engine.DeleteCredential(encoded)
	case *bindingpb.EngineCommand_EndpointRegistryGet:
		return engine.startEndpointRegistryGet(value.EndpointRegistryGet)
	case *bindingpb.EngineCommand_EndpointUpsert:
		return engine.startEndpointUpsert(value.EndpointUpsert)
	case *bindingpb.EngineCommand_EndpointDelete:
		return engine.startEndpointDelete(value.EndpointDelete)
	case *bindingpb.EngineCommand_SshCredentialProvision:
		return engine.startSSHCredentialProvision(value.SshCredentialProvision)
	case *bindingpb.EngineCommand_ConnectionPolicyGet:
		return engine.startConnectionPolicyGet(value.ConnectionPolicyGet)
	case *bindingpb.EngineCommand_ConnectionPolicyApply:
		return engine.startConnectionPolicyApply(value.ConnectionPolicyApply)
	case *bindingpb.EngineCommand_ConnectionSnapshotGet:
		return engine.startConnectionSnapshotGet(value.ConnectionSnapshotGet)
	case *bindingpb.EngineCommand_SessionInvalidate:
		return engine.startSessionInvalidate(value.SessionInvalidate)
	case *bindingpb.EngineCommand_EndpointDisconnect:
		return engine.startEndpointDisconnect(value.EndpointDisconnect)
	case *bindingpb.EngineCommand_EndpointCloudPresenceGet:
		return engine.startEndpointCloudPresenceGet(value.EndpointCloudPresenceGet)
	case *bindingpb.EngineCommand_CloudAccountStatusGet:
		return engine.startCloudAccountStatusGet(value.CloudAccountStatusGet)
	case *bindingpb.EngineCommand_CloudAccountLoginStart:
		return engine.startCloudAccountLoginStart(value.CloudAccountLoginStart)
	case *bindingpb.EngineCommand_CloudAccountLoginPoll:
		return engine.startCloudAccountLoginPoll(value.CloudAccountLoginPoll)
	case *bindingpb.EngineCommand_CloudAccountPasswordLogin:
		return engine.startCloudAccountPasswordLogin(value.CloudAccountPasswordLogin)
	case *bindingpb.EngineCommand_CloudAccountDeviceApprove:
		return engine.startCloudAccountDeviceApprove(value.CloudAccountDeviceApprove)
	case *bindingpb.EngineCommand_CloudAccountLogout:
		return engine.startCloudAccountLogout(value.CloudAccountLogout)
	case *bindingpb.EngineCommand_CloudAccountDevicesSync:
		return engine.startCloudAccountDevicesSync(value.CloudAccountDevicesSync)
	case *bindingpb.EngineCommand_SelfRelayConfigGet:
		return engine.startSelfRelayConfigGet(value.SelfRelayConfigGet)
	case *bindingpb.EngineCommand_SelfRelayConfigSet:
		return engine.startSelfRelayConfigSet(value.SelfRelayConfigSet)
	default:
		return 0, fmt.Errorf("engine command is required")
	}
}

func (engine *Engine) cloudPresenceHost() (CloudPresenceHost, error) {
	host, ok := engine.host.(CloudPresenceHost)
	if !ok {
		return nil, fmt.Errorf("binding host does not support Cloud presence operations")
	}
	return host, nil
}

func (engine *Engine) startEndpointCloudPresenceGet(request *bindingpb.EndpointCloudPresenceGetRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetEndpointId() == "" {
		return 0, fmt.Errorf("endpoint Cloud presence request is incomplete")
	}
	host, err := engine.cloudPresenceHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runEndpointCloudPresenceGet(handle, operationContext, host, proto.Clone(request).(*bindingpb.EndpointCloudPresenceGetRequest))
	return handle, nil
}

func (engine *Engine) endpointDisconnectionHost() (EndpointDisconnectionHost, error) {
	host, ok := engine.host.(EndpointDisconnectionHost)
	if !ok {
		return nil, fmt.Errorf("binding host does not support endpoint disconnection")
	}
	return host, nil
}

func (engine *Engine) startEndpointDisconnect(request *bindingpb.EndpointDisconnectRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetEndpointId() == "" {
		return 0, fmt.Errorf("endpoint disconnect request is incomplete")
	}
	host, err := engine.endpointDisconnectionHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runEndpointDisconnect(handle, operationContext, host, proto.Clone(request).(*bindingpb.EndpointDisconnectRequest))
	return handle, nil
}

func (engine *Engine) sessionInvalidationHost() (SessionInvalidationHost, error) {
	host, ok := engine.host.(SessionInvalidationHost)
	if !ok {
		return nil, fmt.Errorf("binding host does not support session invalidation")
	}
	return host, nil
}

func (engine *Engine) startSessionInvalidate(request *bindingpb.SessionInvalidateRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetSessionHandle() == 0 {
		return 0, fmt.Errorf("session invalidate request is incomplete")
	}
	host, err := engine.sessionInvalidationHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, session, err := engine.startSessionOperation(request.GetSessionHandle())
	if err != nil {
		return 0, err
	}
	go engine.runSessionInvalidate(handle, operationContext, host, session, proto.Clone(request).(*bindingpb.SessionInvalidateRequest))
	return handle, nil
}

func (engine *Engine) connectionPolicyHost() (ConnectionPolicyHost, error) {
	host, ok := engine.host.(ConnectionPolicyHost)
	if !ok {
		return nil, fmt.Errorf("binding host does not support connection policy operations")
	}
	return host, nil
}

func (engine *Engine) startConnectionPolicyGet(request *bindingpb.ConnectionPolicyGetRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetEndpointId() == "" {
		return 0, fmt.Errorf("connection policy get request is incomplete")
	}
	host, err := engine.connectionPolicyHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runConnectionPolicyGet(handle, operationContext, host, proto.Clone(request).(*bindingpb.ConnectionPolicyGetRequest))
	return handle, nil
}

func (engine *Engine) startConnectionPolicyApply(request *bindingpb.ConnectionPolicyApplyRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetEndpointId() == "" || request.GetPolicy() == nil {
		return 0, fmt.Errorf("connection policy apply request is incomplete")
	}
	host, err := engine.connectionPolicyHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runConnectionPolicyApply(handle, operationContext, host, proto.Clone(request).(*bindingpb.ConnectionPolicyApplyRequest))
	return handle, nil
}

func (engine *Engine) startConnectionSnapshotGet(request *bindingpb.ConnectionSnapshotGetRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetSessionHandle() == 0 {
		return 0, fmt.Errorf("connection snapshot get request is incomplete")
	}
	handle, operationContext, session, err := engine.startSessionOperation(request.GetSessionHandle())
	if err != nil {
		return 0, err
	}
	go engine.runConnectionSnapshotGet(handle, operationContext, session, proto.Clone(request).(*bindingpb.ConnectionSnapshotGetRequest))
	return handle, nil
}

func (engine *Engine) sshCredentialHost() (SSHCredentialHost, error) {
	host, ok := engine.host.(SSHCredentialHost)
	if !ok {
		return nil, fmt.Errorf("binding host does not support SSH credential provisioning")
	}
	return host, nil
}

func (engine *Engine) startSSHCredentialProvision(request *bindingpb.SSHCredentialProvisionRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetEndpointId() == "" || request.GetRouteId() == "" {
		return 0, fmt.Errorf("SSH credential provision request is incomplete")
	}
	host, err := engine.sshCredentialHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runSSHCredentialProvision(handle, operationContext, host, proto.Clone(request).(*bindingpb.SSHCredentialProvisionRequest))
	return handle, nil
}

func (engine *Engine) registryHost() (EndpointRegistryHost, error) {
	host, ok := engine.host.(EndpointRegistryHost)
	if !ok {
		return nil, fmt.Errorf("binding host does not support endpoint registry operations")
	}
	return host, nil
}

func (engine *Engine) startEndpointRegistryGet(request *bindingpb.EndpointRegistryGetRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" {
		return 0, fmt.Errorf("endpoint registry get request is incomplete")
	}
	host, err := engine.registryHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runEndpointRegistryGet(handle, operationContext, host, proto.Clone(request).(*bindingpb.EndpointRegistryGetRequest))
	return handle, nil
}

func (engine *Engine) startEndpointUpsert(request *bindingpb.EndpointUpsertRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetEndpoint() == nil {
		return 0, fmt.Errorf("endpoint upsert request is incomplete")
	}
	host, err := engine.registryHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runEndpointUpsert(handle, operationContext, host, proto.Clone(request).(*bindingpb.EndpointUpsertRequest))
	return handle, nil
}

func (engine *Engine) startEndpointDelete(request *bindingpb.EndpointDeleteRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetEndpointId() == "" {
		return 0, fmt.Errorf("endpoint delete request is incomplete")
	}
	host, err := engine.registryHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runEndpointDelete(handle, operationContext, host, proto.Clone(request).(*bindingpb.EndpointDeleteRequest))
	return handle, nil
}

// ImportPairing 解析 bindingpb.ImportPairingRequest 并异步请求可选 PairingHost。
// 完成结果只通过 NextEvent 发布；binding 不解析二维码、ticket 或 credential 内容。
func (engine *Engine) ImportPairing(payload []byte) (uint64, error) {
	if err := validatePayload(payload); err != nil {
		return 0, err
	}
	request := &bindingpb.ImportPairingRequest{}
	if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(payload, request); err != nil {
		return 0, fmt.Errorf("decode import pairing request: %w", err)
	}
	if request.GetRequestId() == "" || request.GetPortablePayload() == "" {
		return 0, fmt.Errorf("import pairing request is incomplete")
	}
	host, ok := engine.host.(PairingHost)
	if !ok {
		return 0, fmt.Errorf("binding host does not support pairing import")
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runImportPairing(handle, operationContext, host, proto.Clone(request).(*bindingpb.ImportPairingRequest))
	return handle, nil
}

// DeleteCredential 解析 bindingpb.DeleteCredentialRequest 并异步删除平台 credential。
// 它不撤销 pool grant；结果只通过 NextEvent 发布并需要显式 Release operation handle。
func (engine *Engine) DeleteCredential(payload []byte) (uint64, error) {
	if err := validatePayload(payload); err != nil {
		return 0, err
	}
	request := &bindingpb.DeleteCredentialRequest{}
	if err := (proto.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(payload, request); err != nil {
		return 0, fmt.Errorf("decode delete credential request: %w", err)
	}
	if request.GetRequestId() == "" || request.GetCredentialRef() == "" {
		return 0, fmt.Errorf("delete credential request is incomplete")
	}
	host, ok := engine.host.(CredentialHost)
	if !ok {
		return 0, fmt.Errorf("binding host does not support credential deletion")
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runDeleteCredential(handle, operationContext, host, proto.Clone(request).(*bindingpb.DeleteCredentialRequest))
	return handle, nil
}

func (engine *Engine) runImportPairing(handle uint64, ctx context.Context, host PairingHost, request *bindingpb.ImportPairingRequest) {
	result, err := host.ImportPairing(ctx, request)
	if ctx.Err() != nil {
		result = nil
		err = ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.ImportPairingResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.ImportPairingResult)
	}
	result.RequestId = request.GetRequestId()
	result.OperationHandle = handle
	if err != nil {
		// 只记录错误链，不记录一次性 pairing payload、grant 或平台 credential。
		log.Printf("anytty binding pairing failed: %v", err)
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_ImportPairing{ImportPairing: result}})
}

func (engine *Engine) runDeleteCredential(handle uint64, ctx context.Context, host CredentialHost, request *bindingpb.DeleteCredentialRequest) {
	err := host.DeleteCredential(ctx, request)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	engine.markOperationDone(handle)
	result := &bindingpb.DeleteCredentialResult{RequestId: request.GetRequestId(), OperationHandle: handle}
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_DeleteCredential{DeleteCredential: result}})
}

func (engine *Engine) runEndpointRegistryGet(handle uint64, ctx context.Context, host EndpointRegistryHost, request *bindingpb.EndpointRegistryGetRequest) {
	result, err := host.GetEndpointRegistry(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.EndpointRegistryGetResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.EndpointRegistryGetResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_EndpointRegistryGet{EndpointRegistryGet: result}})
}

func (engine *Engine) runEndpointUpsert(handle uint64, ctx context.Context, host EndpointRegistryHost, request *bindingpb.EndpointUpsertRequest) {
	result, err := host.UpsertEndpoint(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.EndpointUpsertResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.EndpointUpsertResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_EndpointUpsert{EndpointUpsert: result}})
}

func (engine *Engine) runEndpointDelete(handle uint64, ctx context.Context, host EndpointRegistryHost, request *bindingpb.EndpointDeleteRequest) {
	result, err := host.DeleteEndpoint(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.EndpointDeleteResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.EndpointDeleteResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_EndpointDelete{EndpointDelete: result}})
}

func (engine *Engine) runSSHCredentialProvision(handle uint64, ctx context.Context, host SSHCredentialHost, request *bindingpb.SSHCredentialProvisionRequest) {
	result, err := host.ProvisionSSHCredential(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.SSHCredentialProvisionResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.SSHCredentialProvisionResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_SshCredentialProvision{SshCredentialProvision: result}})
}

func (engine *Engine) runConnectionPolicyGet(handle uint64, ctx context.Context, host ConnectionPolicyHost, request *bindingpb.ConnectionPolicyGetRequest) {
	result, err := host.GetConnectionPolicy(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.ConnectionPolicyGetResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.ConnectionPolicyGetResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_ConnectionPolicyGet{ConnectionPolicyGet: result}})
}

func (engine *Engine) runConnectionPolicyApply(handle uint64, ctx context.Context, host ConnectionPolicyHost, request *bindingpb.ConnectionPolicyApplyRequest) {
	result, err := host.ApplyConnectionPolicy(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.ConnectionPolicyApplyResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.ConnectionPolicyApplyResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_ConnectionPolicyApply{ConnectionPolicyApply: result}})
}

func (engine *Engine) runConnectionSnapshotGet(handle uint64, ctx context.Context, session clientruntime.ApplicationReadyPeerSession, request *bindingpb.ConnectionSnapshotGetRequest) {
	var snapshot *bindingpb.ConnectionSnapshot
	var err error
	if provider, ok := session.(clientruntime.ConnectionSnapshotProvider); !ok {
		err = fmt.Errorf("application session does not expose a connection snapshot")
	} else if value, valid := provider.ConnectionSnapshot(time.Now().UTC()); !valid {
		err = fmt.Errorf("application session connection snapshot is unavailable")
	} else {
		snapshot = connectionSnapshotToProto(value)
	}
	if ctx.Err() != nil {
		snapshot, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	result := &bindingpb.ConnectionSnapshotGetResult{
		RequestId: request.GetRequestId(), OperationHandle: handle, SessionHandle: request.GetSessionHandle(), Connection: snapshot,
	}
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_ConnectionSnapshotGet{ConnectionSnapshotGet: result}})
}

func (engine *Engine) runSessionInvalidate(handle uint64, ctx context.Context, host SessionInvalidationHost, session clientruntime.ApplicationReadyPeerSession, request *bindingpb.SessionInvalidateRequest) {
	err := host.InvalidateSession(ctx, session.Stamp())
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	engine.markOperationDone(handle)
	result := &bindingpb.SessionInvalidateResult{
		RequestId: request.GetRequestId(), OperationHandle: handle, SessionHandle: request.GetSessionHandle(),
	}
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_SessionInvalidate{SessionInvalidate: result}})
}

func (engine *Engine) runEndpointDisconnect(handle uint64, ctx context.Context, host EndpointDisconnectionHost, request *bindingpb.EndpointDisconnectRequest) {
	err := host.DisconnectEndpoint(ctx, endpoint.EndpointID(request.GetEndpointId()))
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	engine.markOperationDone(handle)
	result := &bindingpb.EndpointDisconnectResult{
		RequestId: request.GetRequestId(), OperationHandle: handle, EndpointId: request.GetEndpointId(),
	}
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_EndpointDisconnect{EndpointDisconnect: result}})
}

func (engine *Engine) runEndpointCloudPresenceGet(handle uint64, ctx context.Context, host CloudPresenceHost, request *bindingpb.EndpointCloudPresenceGetRequest) {
	result, err := host.GetEndpointCloudPresence(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.EndpointCloudPresenceGetResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.EndpointCloudPresenceGetResult)
	}
	result.RequestId, result.OperationHandle, result.EndpointId = request.GetRequestId(), handle, request.GetEndpointId()
	if err != nil {
		result.Error = apiError(err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_EndpointCloudPresenceGet{EndpointCloudPresenceGet: result}})
}

func (engine *Engine) cloudAccountHost() (CloudAccountHost, error) {
	host, ok := engine.host.(CloudAccountHost)
	if !ok {
		return nil, fmt.Errorf("binding host does not support Cloud account operations")
	}
	return host, nil
}

func (engine *Engine) selfRelayConfigHost() (SelfRelayConfigHost, error) {
	host, ok := engine.host.(SelfRelayConfigHost)
	if !ok {
		return nil, fmt.Errorf("binding host does not support self-hosted relay configuration")
	}
	return host, nil
}

func (engine *Engine) startCloudAccountStatusGet(request *bindingpb.CloudAccountStatusGetRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" {
		return 0, fmt.Errorf("cloud account status request is incomplete")
	}
	host, err := engine.cloudAccountHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runCloudAccountStatusGet(handle, operationContext, host, proto.Clone(request).(*bindingpb.CloudAccountStatusGetRequest))
	return handle, nil
}

func (engine *Engine) startCloudAccountLoginStart(request *bindingpb.CloudAccountLoginStartRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" {
		return 0, fmt.Errorf("cloud account login start request is incomplete")
	}
	host, err := engine.cloudAccountHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runCloudAccountLoginStart(handle, operationContext, host, proto.Clone(request).(*bindingpb.CloudAccountLoginStartRequest))
	return handle, nil
}

func (engine *Engine) startCloudAccountLoginPoll(request *bindingpb.CloudAccountLoginPollRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetDeviceCode() == "" {
		return 0, fmt.Errorf("cloud account login poll request is incomplete")
	}
	host, err := engine.cloudAccountHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runCloudAccountLoginPoll(handle, operationContext, host, proto.Clone(request).(*bindingpb.CloudAccountLoginPollRequest))
	return handle, nil
}

func (engine *Engine) startCloudAccountPasswordLogin(request *bindingpb.CloudAccountPasswordLoginRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || strings.TrimSpace(request.GetLogin()) == "" || request.GetPassword() == "" {
		return 0, fmt.Errorf("cloud account password login request is incomplete")
	}
	host, err := engine.cloudAccountHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runCloudAccountPasswordLogin(handle, operationContext, host, proto.Clone(request).(*bindingpb.CloudAccountPasswordLoginRequest))
	return handle, nil
}

func (engine *Engine) startCloudAccountDeviceApprove(request *bindingpb.CloudAccountDeviceApproveRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || strings.TrimSpace(request.GetUserCode()) == "" {
		return 0, fmt.Errorf("cloud account device approve request is incomplete")
	}
	host, err := engine.cloudAccountHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runCloudAccountDeviceApprove(handle, operationContext, host, proto.Clone(request).(*bindingpb.CloudAccountDeviceApproveRequest))
	return handle, nil
}

func (engine *Engine) startCloudAccountLogout(request *bindingpb.CloudAccountLogoutRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" {
		return 0, fmt.Errorf("cloud account logout request is incomplete")
	}
	host, err := engine.cloudAccountHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runCloudAccountLogout(handle, operationContext, host, proto.Clone(request).(*bindingpb.CloudAccountLogoutRequest))
	return handle, nil
}

func (engine *Engine) startCloudAccountDevicesSync(request *bindingpb.CloudAccountDevicesSyncRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" {
		return 0, fmt.Errorf("cloud account devices sync request is incomplete")
	}
	host, err := engine.cloudAccountHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runCloudAccountDevicesSync(handle, operationContext, host, proto.Clone(request).(*bindingpb.CloudAccountDevicesSyncRequest))
	return handle, nil
}

func (engine *Engine) startSelfRelayConfigGet(request *bindingpb.SelfRelayConfigGetRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" {
		return 0, fmt.Errorf("self-hosted relay config get request is incomplete")
	}
	host, err := engine.selfRelayConfigHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runSelfRelayConfigGet(handle, operationContext, host, proto.Clone(request).(*bindingpb.SelfRelayConfigGetRequest))
	return handle, nil
}

func (engine *Engine) startSelfRelayConfigSet(request *bindingpb.SelfRelayConfigSetRequest) (uint64, error) {
	if request == nil || request.GetRequestId() == "" || request.GetConfig() == nil {
		return 0, fmt.Errorf("self-hosted relay config set request is incomplete")
	}
	host, err := engine.selfRelayConfigHost()
	if err != nil {
		return 0, err
	}
	handle, operationContext, err := engine.startOperation()
	if err != nil {
		return 0, err
	}
	go engine.runSelfRelayConfigSet(handle, operationContext, host, proto.Clone(request).(*bindingpb.SelfRelayConfigSetRequest))
	return handle, nil
}

func cloudAccountAPIError(operation string, err error) *apipb.ApiError {
	if err == nil {
		return nil
	}
	log.Printf("anytty cloud failure op=%s error=%v", operation, err)
	apiErr := apiError(err)
	if apiErr != nil && apiErr.GetMessage() == "binding operation failed" {
		if msg := sanitizeOperationError(err); msg != "" {
			apiErr.Message = msg
		}
	}
	return apiErr
}

func sanitizeOperationError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.Join(strings.Fields(strings.TrimSpace(err.Error())), " ")
	const maxLen = 240
	if len(msg) > maxLen {
		msg = msg[:maxLen] + "..."
	}
	return msg
}

func (engine *Engine) runCloudAccountStatusGet(handle uint64, ctx context.Context, host CloudAccountHost, request *bindingpb.CloudAccountStatusGetRequest) {
	result, err := host.GetCloudAccountStatus(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.CloudAccountStatusResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.CloudAccountStatusResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = cloudAccountAPIError("cloud_account_status_get", err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_CloudAccountStatusGet{CloudAccountStatusGet: result}})
}

func (engine *Engine) runCloudAccountLoginStart(handle uint64, ctx context.Context, host CloudAccountHost, request *bindingpb.CloudAccountLoginStartRequest) {
	result, err := host.StartCloudAccountLogin(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.CloudAccountLoginStartResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.CloudAccountLoginStartResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = cloudAccountAPIError("cloud_account_login_start", err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_CloudAccountLoginStart{CloudAccountLoginStart: result}})
}

func (engine *Engine) runCloudAccountLoginPoll(handle uint64, ctx context.Context, host CloudAccountHost, request *bindingpb.CloudAccountLoginPollRequest) {
	result, err := host.PollCloudAccountLogin(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.CloudAccountLoginPollResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.CloudAccountLoginPollResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = cloudAccountAPIError("cloud_account_login_poll", err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_CloudAccountLoginPoll{CloudAccountLoginPoll: result}})
}

func (engine *Engine) runCloudAccountPasswordLogin(handle uint64, ctx context.Context, host CloudAccountHost, request *bindingpb.CloudAccountPasswordLoginRequest) {
	result, err := host.LoginCloudAccountWithPassword(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.CloudAccountPasswordLoginResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.CloudAccountPasswordLoginResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = cloudAccountAPIError("cloud_account_password_login", err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_CloudAccountPasswordLogin{CloudAccountPasswordLogin: result}})
}

func (engine *Engine) runCloudAccountDeviceApprove(handle uint64, ctx context.Context, host CloudAccountHost, request *bindingpb.CloudAccountDeviceApproveRequest) {
	result, err := host.ApproveCloudDeviceLogin(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.CloudAccountDeviceApproveResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.CloudAccountDeviceApproveResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = cloudAccountAPIError("cloud_account_device_approve", err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_CloudAccountDeviceApprove{CloudAccountDeviceApprove: result}})
}

func (engine *Engine) runCloudAccountLogout(handle uint64, ctx context.Context, host CloudAccountHost, request *bindingpb.CloudAccountLogoutRequest) {
	result, err := host.LogoutCloudAccount(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.CloudAccountLogoutResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.CloudAccountLogoutResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = cloudAccountAPIError("cloud_account_logout", err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_CloudAccountLogout{CloudAccountLogout: result}})
}

func (engine *Engine) runCloudAccountDevicesSync(handle uint64, ctx context.Context, host CloudAccountHost, request *bindingpb.CloudAccountDevicesSyncRequest) {
	result, err := host.SyncCloudAccountDevices(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.CloudAccountDevicesSyncResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.CloudAccountDevicesSyncResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = cloudAccountAPIError("cloud_account_devices_sync", err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_CloudAccountDevicesSync{CloudAccountDevicesSync: result}})
}

func (engine *Engine) runSelfRelayConfigGet(handle uint64, ctx context.Context, host SelfRelayConfigHost, request *bindingpb.SelfRelayConfigGetRequest) {
	result, err := host.GetSelfRelayConfig(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.SelfRelayConfigResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.SelfRelayConfigResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = cloudAccountAPIError("self_relay_config_get", err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_SelfRelayConfigGet{SelfRelayConfigGet: result}})
}

func (engine *Engine) runSelfRelayConfigSet(handle uint64, ctx context.Context, host SelfRelayConfigHost, request *bindingpb.SelfRelayConfigSetRequest) {
	result, err := host.SetSelfRelayConfig(ctx, request)
	if ctx.Err() != nil {
		result, err = nil, ctx.Err()
	}
	engine.markOperationDone(handle)
	if result == nil {
		result = &bindingpb.SelfRelayConfigResult{}
	} else {
		result = proto.Clone(result).(*bindingpb.SelfRelayConfigResult)
	}
	result.RequestId, result.OperationHandle = request.GetRequestId(), handle
	if err != nil {
		result.Error = cloudAccountAPIError("self_relay_config_set", err)
	}
	engine.emitForHandle(handle, &bindingpb.EventEnvelope{Event: &bindingpb.EventEnvelope_SelfRelayConfigSet{SelfRelayConfigSet: result}})
}
