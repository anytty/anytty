// Command anytty-desktop-host is a development-only desktop signaling host.
//
// It exposes an authenticated offer/answer HTTP endpoint and streams a local
// H.264 test pattern through the production AnyTTY desktop session. It is a
// bring-up harness for the native mobile client, not a production endpoint:
// production signaling must run inside the authenticated access layer.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/pion/webrtc/v4"
)

type hostSession struct {
	session *desktop.Session
	cancel  context.CancelFunc
	cmd     *exec.Cmd
}

type hostServer struct {
	token    string
	width    int
	height   int
	fps      int
	mu       sync.Mutex
	sessions map[string]*hostSession
}

type offerResponse struct {
	SessionID string `json:"sessionId"`
	Offer     string `json:"offer"`
}

type answerRequest struct {
	SessionID string `json:"sessionId"`
	Answer    string `json:"answer"`
}

func main() {
	listen := flag.String("listen", "0.0.0.0:8787", "HTTP listen address")
	token := flag.String("token", "", "bearer token (generated when empty)")
	width := flag.Int("width", 1280, "test-pattern width")
	height := flag.Int("height", 720, "test-pattern height")
	fps := flag.Int("fps", 30, "test-pattern frame rate")
	flag.Parse()

	if *token == "" {
		generated, err := randomHex(16)
		if err != nil {
			log.Fatalf("generate token: %v", err)
		}
		*token = generated
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		log.Printf("warning: ffmpeg is unavailable; test-pattern streams will fail")
	}

	server := newHostServer(*token, *width, *height, *fps)
	httpServer := &http.Server{
		Addr:              *listen,
		Handler:           server,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	log.Printf("AnyTTY desktop dev host listening on %s", *listen)
	log.Printf("token: %s", *token)
	log.Printf("test pattern: %dx%d @ %d fps", *width, *height, *fps)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
	server.closeAll()
}

func newHostServer(token string, width, height, fps int) *hostServer {
	return &hostServer{
		token:    token,
		width:    width,
		height:   height,
		fps:      fps,
		sessions: make(map[string]*hostSession),
	}
}

func (s *hostServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
	mux.HandleFunc("/v1/desktop/offer", s.auth(s.handleOffer))
	mux.HandleFunc("/v1/desktop/answer", s.auth(s.handleAnswer))
	mux.HandleFunc("/v1/desktop/session/", s.auth(s.handleSession))
	mux.ServeHTTP(w, r)
}

func (s *hostServer) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := strings.TrimSpace(r.Header.Get("Authorization"))
		token := strings.TrimPrefix(header, "Bearer ")
		if token == "" {
			token = r.URL.Query().Get("token")
		}
		if s.token != "" && token != s.token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *hostServer) handleOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	session, err := desktop.NewSession(desktop.SessionOptions{
		OnInput: func(message []byte) {
			log.Printf("desktop input: %s", message)
		},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	offer, err := session.Offer()
	if err != nil {
		_ = session.Close()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	id, err := randomHex(12)
	if err != nil {
		_ = session.Close()
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.mu.Lock()
	s.sessions[id] = &hostSession{session: session}
	s.mu.Unlock()
	log.Printf("desktop %s: offer created", id)
	writeJSON(w, http.StatusOK, offerResponse{SessionID: id, Offer: offer.SDP})
}

func (s *hostServer) handleAnswer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var request answerRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		http.Error(w, "invalid answer", http.StatusBadRequest)
		return
	}
	request.SessionID = strings.TrimSpace(request.SessionID)
	s.mu.Lock()
	entry := s.sessions[request.SessionID]
	s.mu.Unlock()
	if entry == nil {
		http.Error(w, "unknown session", http.StatusNotFound)
		return
	}
	if err := entry.session.SetAnswer(webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  request.Answer,
	}); err != nil {
		log.Printf("desktop %s: answer rejected: %v", request.SessionID, err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	log.Printf("desktop %s: answer accepted", request.SessionID)
	s.startTestPattern(request.SessionID, entry)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *hostServer) startTestPattern(id string, entry *hostSession) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if current := s.sessions[id]; current == entry {
		entry.cancel = cancel
	}
	s.mu.Unlock()

	go func() {
		if err := entry.session.WaitReady(ctx); err != nil {
			cancel()
			return
		}
		cmd := desktop.TestPatternCommand(s.width, s.height, s.fps)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			log.Printf("desktop %s: stdout pipe: %v", id, err)
			cancel()
			return
		}
		if err := cmd.Start(); err != nil {
			log.Printf("desktop %s: start ffmpeg: %v", id, err)
			cancel()
			return
		}
		s.mu.Lock()
		if current := s.sessions[id]; current == entry {
			entry.cmd = cmd
		}
		s.mu.Unlock()
		log.Printf("desktop %s: test pattern started", id)
		if err := desktop.StreamH264(ctx, stdout, entry.session, s.fps); err != nil && !errors.Is(err, context.Canceled) {
			log.Printf("desktop %s: stream: %v", id, err)
		}
		_ = cmd.Wait()
		cancel()
	}()
}

func (s *hostServer) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/desktop/session/")
	s.mu.Lock()
	entry := s.sessions[id]
	delete(s.sessions, id)
	s.mu.Unlock()
	if entry == nil {
		http.Error(w, "unknown session", http.StatusNotFound)
		return
	}
	closeHostSession(entry)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *hostServer) closeAll() {
	s.mu.Lock()
	sessions := make([]*hostSession, 0, len(s.sessions))
	for id, entry := range s.sessions {
		delete(s.sessions, id)
		sessions = append(sessions, entry)
	}
	s.mu.Unlock()
	for _, entry := range sessions {
		closeHostSession(entry)
	}
}

func closeHostSession(entry *hostSession) {
	if entry.cancel != nil {
		entry.cancel()
	}
	if entry.cmd != nil && entry.cmd.Process != nil {
		_ = entry.cmd.Process.Kill()
	}
	_ = entry.session.Close()
}

func randomHex(bytes int) (string, error) {
	buffer := make([]byte, bytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
