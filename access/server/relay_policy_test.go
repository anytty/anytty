package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anytty/anytty/access/files"
	"github.com/anytty/anytty/proto/access/apipb"
	sharedtransport "github.com/anytty/anytty/shared/transport"
)

type relayPolicyHintTransportSession struct {
	sharedtransport.Session
	restricted        bool
	allowDesktop      bool
	allowFileTransfer bool
}

func (s *relayPolicyHintTransportSession) RelayRestricted() bool   { return s.restricted }
func (s *relayPolicyHintTransportSession) AllowDesktop() bool      { return s.allowDesktop }
func (s *relayPolicyHintTransportSession) AllowFileTransfer() bool { return s.allowFileTransfer }

var _ sharedtransport.RelayPolicyHint = (*relayPolicyHintTransportSession)(nil)

func newRelayPolicyTestSession(t *testing.T, ts sharedtransport.Session, desktopSvc *recordingDesktopService) *session {
	t.Helper()
	fileSvc, err := files.NewService(files.Config{TransferDir: filepath.Join(t.TempDir(), "transfers")})
	if err != nil {
		t.Fatalf("files.NewService: %v", err)
	}
	sessCtx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	srv := &Server{
		cfg:   Config{Desktop: desktopSvc},
		files: fileSvc,
	}
	return &session{
		server:           srv,
		transportSession: ts,
		sessionCtx:       sessCtx,
		sessionCancel:    cancel,
		channels:         make(map[uint16]*streamBinding),
		tokens:           make(map[string]*streamBinding),
		retired:          make(map[uint16]struct{}),
		resourceNotify:   make(chan struct{}),
	}
}

func relayPolicyStamp() *apipb.EndpointSessionStamp {
	return &apipb.EndpointSessionStamp{
		EndpointId: "ep-test",
		RouteId:    "route-test",
		Generation: 1,
	}
}

func relayPolicyCmd(cmd *apipb.CommandEnvelope) *apipb.CommandEnvelope {
	cmd.Context = &apipb.RequestContext{
		RequestId:  "req-relay-policy",
		ApiVersion: &apipb.ApiVersion{Major: 1, Minor: 0},
		Session:    relayPolicyStamp(),
	}
	return cmd
}

func relayPolicyOp(id string) *apipb.OperationStamp {
	return &apipb.OperationStamp{
		Session:     relayPolicyStamp(),
		OperationId: id,
	}
}

func assertRouteForbidden(t *testing.T, err error, wantSubstr string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected forbidden routeError containing %q, got nil", wantSubstr)
	}
	var routeErr *routeError
	if !errors.As(err, &routeErr) {
		t.Fatalf("expected *routeError, got %T (%v)", err, err)
	}
	if routeErr.apiError.GetCode() != apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN {
		t.Fatalf("error code = %v, want %v (msg=%q)", routeErr.apiError.GetCode(), apipb.ApiErrorCode_API_ERROR_CODE_FORBIDDEN, routeErr.apiError.GetMessage())
	}
	if !strings.Contains(routeErr.apiError.GetMessage(), wantSubstr) {
		t.Fatalf("error message = %q, want substring %q", routeErr.apiError.GetMessage(), wantSubstr)
	}
}

func TestRelayPolicyUnrestrictedAllowsDesktopAndFileRW(t *testing.T) {
	cases := []struct {
		name string
		ts   sharedtransport.Session
	}{
		{name: "no_hint_transport", ts: nil},
		{name: "unrestricted_p2p_or_selfrelay", ts: &relayPolicyHintTransportSession{restricted: false, allowDesktop: false, allowFileTransfer: false}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			desktopSvc := &recordingDesktopService{}
			sess := newRelayPolicyTestSession(t, tc.ts, desktopSvc)
			ctx := context.Background()

			// Desktop open allowed.
			deskRes, err := sess.executeDesktop(ctx, relayPolicyCmd(&apipb.CommandEnvelope{
				Command: &apipb.CommandEnvelope_DesktopSessionOpen{
					DesktopSessionOpen: &apipb.DesktopSessionOpenCommand{Width: 1920, Height: 1080, Fps: 60},
				},
			}))
			if err != nil {
				t.Fatalf("DesktopSessionOpen failed on unrestricted session: %v", err)
			}
			if deskRes.GetDesktopSessionOpen() == nil {
				t.Fatal("missing DesktopSessionOpenResult")
			}

			// File list, stat, preview, download, upload, mkdir, rename, copy, move, delete all allowed.
			root := t.TempDir()
			hello := filepath.Join(root, "hello.txt")
			if err := os.WriteFile(hello, []byte("hello"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileList{FileList: &apipb.FileListCommand{Path: root}}})); err != nil {
				t.Fatalf("FileList: %v", err)
			}
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileStat{FileStat: &apipb.FileStatCommand{Path: hello}}})); err != nil {
				t.Fatalf("FileStat: %v", err)
			}
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FilePreview{FilePreview: &apipb.FilePreviewCommand{Path: hello}}})); err != nil {
				t.Fatalf("FilePreview: %v", err)
			}
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileDownloadOpen{FileDownloadOpen: &apipb.FileDownloadOpenCommand{Path: hello, Operation: relayPolicyOp("op-dl-1")}}})); err != nil {
				t.Fatalf("FileDownloadOpen: %v", err)
			}
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileUploadOpen{FileUploadOpen: &apipb.FileUploadOpenCommand{Path: filepath.Join(root, "up.bin"), Size: 4, Overwrite: true, Operation: relayPolicyOp("op-ul-1")}}})); err != nil {
				t.Fatalf("FileUploadOpen: %v", err)
			}
			sub := filepath.Join(root, "sub")
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileMkdir{FileMkdir: &apipb.FileMkdirCommand{Path: sub}}})); err != nil {
				t.Fatalf("FileMkdir: %v", err)
			}
			renamed := filepath.Join(root, "renamed.txt")
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileRename{FileRename: &apipb.FileRenameCommand{Path: hello, NewPath: renamed}}})); err != nil {
				t.Fatalf("FileRename: %v", err)
			}
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileCopy{FileCopy: &apipb.FileCopyCommand{Paths: []string{renamed}, TargetDirectory: sub}}})); err != nil {
				t.Fatalf("FileCopy: %v", err)
			}
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileMove{FileMove: &apipb.FileMoveCommand{Paths: []string{filepath.Join(sub, "renamed.txt")}, TargetDirectory: root, Overwrite: true}}})); err != nil {
				t.Fatalf("FileMove: %v", err)
			}
			if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileDelete{FileDelete: &apipb.FileDeleteCommand{Path: renamed}}})); err != nil {
				t.Fatalf("FileDelete: %v", err)
			}
		})
	}
}

func TestRelayPolicyFreeOfficialRelayAllowsListStatDeniesDesktopAndFileRW(t *testing.T) {
	desktopSvc := &recordingDesktopService{}
	sess := newRelayPolicyTestSession(t, &relayPolicyHintTransportSession{
		restricted:        true,
		allowDesktop:      false,
		allowFileTransfer: false,
	}, desktopSvc)
	ctx := context.Background()

	// Desktop must be denied cleanly with forbidden error and never open capture.
	_, err := sess.executeDesktop(ctx, relayPolicyCmd(&apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_DesktopSessionOpen{
			DesktopSessionOpen: &apipb.DesktopSessionOpenCommand{Width: 1920, Height: 1080, Fps: 60},
		},
	}))
	assertRouteForbidden(t, err, "official free relay")
	if desktopSvc.lastReq.Width != 0 {
		t.Fatalf("Desktop service Open was invoked despite relay restriction: %+v", desktopSvc.lastReq)
	}

	root := t.TempDir()
	hello := filepath.Join(root, "hello.txt")
	if err := os.WriteFile(hello, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Read-only directory listing & stat MUST remain allowed.
	listRes, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileList{FileList: &apipb.FileListCommand{Path: root}}}))
	if err != nil {
		t.Fatalf("FileList must be allowed on free official relay: %v", err)
	}
	if len(listRes.GetFileList().GetEntries()) != 1 {
		t.Fatalf("FileList entries = %d, want 1", len(listRes.GetFileList().GetEntries()))
	}
	statRes, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileStat{FileStat: &apipb.FileStatCommand{Path: hello}}}))
	if err != nil {
		t.Fatalf("FileStat must be allowed on free official relay: %v", err)
	}
	if statRes.GetFileStat().GetEntry().GetName() != "hello.txt" {
		t.Fatalf("FileStat entry = %+v", statRes.GetFileStat().GetEntry())
	}

	// Downloads, uploads, previews, and mutations MUST be denied.
	deniedCommands := []struct {
		name string
		cmd  *apipb.CommandEnvelope
	}{
		{name: "FilePreview", cmd: relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FilePreview{FilePreview: &apipb.FilePreviewCommand{Path: hello}}})},
		{name: "FileDownloadOpen", cmd: relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileDownloadOpen{FileDownloadOpen: &apipb.FileDownloadOpenCommand{Path: hello, Operation: relayPolicyOp("op-dl-free")}}})},
		{name: "FileUploadOpen", cmd: relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileUploadOpen{FileUploadOpen: &apipb.FileUploadOpenCommand{Path: filepath.Join(root, "up.bin"), Size: 4, Overwrite: true, Operation: relayPolicyOp("op-ul-free")}}})},
		{name: "FileMkdir", cmd: relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileMkdir{FileMkdir: &apipb.FileMkdirCommand{Path: filepath.Join(root, "sub")}}})},
		{name: "FileRename", cmd: relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileRename{FileRename: &apipb.FileRenameCommand{Path: hello, NewPath: filepath.Join(root, "new.txt")}}})},
		{name: "FileDelete", cmd: relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileDelete{FileDelete: &apipb.FileDeleteCommand{Path: hello}}})},
		{name: "FileCopy", cmd: relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileCopy{FileCopy: &apipb.FileCopyCommand{Paths: []string{hello}, TargetDirectory: root}}})},
		{name: "FileMove", cmd: relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileMove{FileMove: &apipb.FileMoveCommand{Paths: []string{hello}, TargetDirectory: root}}})},
		{name: "FileTransferCancel", cmd: relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileTransferCancel{FileTransferCancel: &apipb.FileTransferCancelCommand{Operation: relayPolicyOp("op-cancel-free"), UploadResume: &apipb.FileUploadResumeHandle{OpaqueToken: []byte("resume-tok")}}}})},
	}
	for _, tc := range deniedCommands {
		t.Run(tc.name, func(t *testing.T) {
			_, err := sess.executeFiles(ctx, tc.cmd)
			assertRouteForbidden(t, err, "official free relay is read-only")
		})
	}
	// Ensure hello.txt was untouched on disk.
	if _, err := os.Stat(hello); err != nil {
		t.Fatalf("hello.txt should still exist after denied mutations: %v", err)
	}
}

func TestRelayPolicyProOfficialRelayAllowsDesktopAndFileRW(t *testing.T) {
	desktopSvc := &recordingDesktopService{}
	sess := newRelayPolicyTestSession(t, &relayPolicyHintTransportSession{
		restricted:        true,
		allowDesktop:      true,
		allowFileTransfer: true,
	}, desktopSvc)
	ctx := context.Background()

	if _, err := sess.executeDesktop(ctx, relayPolicyCmd(&apipb.CommandEnvelope{
		Command: &apipb.CommandEnvelope_DesktopSessionOpen{
			DesktopSessionOpen: &apipb.DesktopSessionOpenCommand{Width: 1920, Height: 1080, Fps: 60},
		},
	})); err != nil {
		t.Fatalf("DesktopSessionOpen failed on Pro official relay: %v", err)
	}

	root := t.TempDir()
	hello := filepath.Join(root, "hello.txt")
	if err := os.WriteFile(hello, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileList{FileList: &apipb.FileListCommand{Path: root}}})); err != nil {
		t.Fatalf("FileList: %v", err)
	}
	if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileDownloadOpen{FileDownloadOpen: &apipb.FileDownloadOpenCommand{Path: hello, Operation: relayPolicyOp("op-dl-pro")}}})); err != nil {
		t.Fatalf("FileDownloadOpen: %v", err)
	}
	if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileUploadOpen{FileUploadOpen: &apipb.FileUploadOpenCommand{Path: filepath.Join(root, "up.bin"), Size: 4, Overwrite: true, Operation: relayPolicyOp("op-ul-pro")}}})); err != nil {
		t.Fatalf("FileUploadOpen: %v", err)
	}
	if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileMkdir{FileMkdir: &apipb.FileMkdirCommand{Path: filepath.Join(root, "sub")}}})); err != nil {
		t.Fatalf("FileMkdir: %v", err)
	}
	if _, err := sess.executeFiles(ctx, relayPolicyCmd(&apipb.CommandEnvelope{Command: &apipb.CommandEnvelope_FileDelete{FileDelete: &apipb.FileDeleteCommand{Path: hello}}})); err != nil {
		t.Fatalf("FileDelete: %v", err)
	}
}
