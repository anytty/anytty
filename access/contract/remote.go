package contract

import (
	"context"
	"errors"
	"time"
)

// ErrRemoteServiceUnavailable 表示当前 access 未装配 remote runtime。
var ErrRemoteServiceUnavailable = errors.New("remote service is not configured")

// RemoteStatus 是 remote runtime 的 core-native 状态投影。
type RemoteStatus struct {
	State, Detail, DeviceID, DeviceName, ControlURL, HubURL, DataDirectory, Mode string
	HubURLs                                                                      []string
	AllowLAN                                                                     bool
	TerminalCount                                                                int
	UpdatedAt                                                                    time.Time
}

type RemoteCloudEdgeMeasurement struct {
	Reachable             bool
	ConnectLatencyMS      uint32
	ConnectionFailureRate float64
	SampleCount           uint32
	MeasuredAt            time.Time
}

type RemoteCloudEdgeCandidate struct {
	EdgeID, Name, Region, PublicEndpoint, Status string
	Online, Eligible, Preferred, Current         bool
	Score                                        float64
	Measurement                                  *RemoteCloudEdgeMeasurement
}

type RemoteCloudEdgeSelection struct {
	DaemonID, PreferredEdgeID, CurrentEdgeID, SelectedEdgeID string
	PreferenceRevision                                       uint64
	Candidates                                               []RemoteCloudEdgeCandidate
	EvaluatedAt                                              time.Time
}

type RemoteCloudStatus struct {
	Enrolled, Enabled, Running, Ready bool
	State, Detail                     string
	DaemonID, AccountID               string
	EdgeID, EdgeName, EdgeRegion      string
	PublicEndpoint, ServerName        string
	LifecycleState                    string
	LifecycleRevision                 uint64
	ActiveSessions                    int
	EnrolledAt, UpdatedAt             time.Time
	RecordPath, DisabledPath          string
}

// RemoteService 是 access 对 remote runtime 的 typed hook。
// 它只接受 core-native 类型，不承接 protocol/application DTO。
type RemoteService interface {
	Status(ctx context.Context) (RemoteStatus, error)
	CloudStatus(ctx context.Context) (RemoteCloudStatus, error)
	CloudEnable(ctx context.Context) (RemoteCloudStatus, error)
	CloudDisable(ctx context.Context) (RemoteCloudStatus, error)
	CloudEdges(ctx context.Context) (RemoteCloudEdgeSelection, error)
	CloudPreferEdge(ctx context.Context, edgeID string, expectedRevision uint64) (RemoteCloudEdgeSelection, error)
	CloudReselectEdge(ctx context.Context) (RemoteCloudEdgeSelection, error)
}
