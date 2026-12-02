package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/anytty/anytty/access/desktop"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

type testHostWriteCloser struct {
	*bytes.Buffer
}

func (testHostWriteCloser) Close() error { return nil }

func TestHostDefaultsToLowLatencyProfile(t *testing.T) {
	server := newHostServer("secret", 1280, 832, 30)
	if server.bitrate != 8000 {
		t.Fatalf("dev host default bitrate = %d kbps, want 8000", server.bitrate)
	}
	var output bytes.Buffer
	entry := &hostSession{
		bitrate:         8000,
		lastBitrateKbps: 8000,
		stdin:           testHostWriteCloser{&output},
	}
	server.source = "screen"
	server.active = entry
	server.applyTargetBitrate(1_000_000)
	if got := output.String(); got != "bitrate 2000\n" {
		t.Fatalf("dev host bitrate command = %q, want clamped 2000 kbps", got)
	}
}

func TestHostOfferRequiresTokenAndReturnsSDP(t *testing.T) {
	server := newHostServer("secret", 320, 180, 30)
	t.Cleanup(server.closeAll)
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)

	unauthorized, err := http.Post(httpServer.URL+"/v1/desktop/offer", "application/json", nil)
	if err != nil {
		t.Fatalf("unauthorized offer: %v", err)
	}
	_ = unauthorized.Body.Close()
	if unauthorized.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized offer status = %d, want 401", unauthorized.StatusCode)
	}

	request, err := http.NewRequest(http.MethodPost, httpServer.URL+"/v1/desktop/offer", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Authorization", "Bearer secret")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("offer status = %d, want 200", response.StatusCode)
	}
	var offer offerResponse
	if err := json.NewDecoder(response.Body).Decode(&offer); err != nil {
		t.Fatalf("decode offer: %v", err)
	}
	if offer.SessionID == "" {
		t.Fatal("offer session id is empty")
	}
	if !strings.Contains(offer.Offer, "m=video") {
		t.Fatalf("offer has no video section: %q", offer.Offer)
	}

	deleteRequest, err := http.NewRequest(http.MethodDelete, httpServer.URL+"/v1/desktop/session/"+offer.SessionID, nil)
	if err != nil {
		t.Fatalf("new delete: %v", err)
	}
	deleteRequest.Header.Set("Authorization", "Bearer secret")
	deleteResponse, err := http.DefaultClient.Do(deleteRequest)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	_ = deleteResponse.Body.Close()
	if deleteResponse.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", deleteResponse.StatusCode)
	}
}

func TestHostAnswerStartsTestPatternForGoClient(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	encoder := "libx264"
	if runtime.GOOS == "darwin" {
		encoder = "h264_videotoolbox"
	}
	if err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-h", "encoder="+encoder).Run(); err != nil {
		t.Skipf("ffmpeg encoder %s is unavailable", encoder)
	}

	server := newHostServer("secret", 320, 180, 30)
	t.Cleanup(server.closeAll)
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)

	offerRequest, err := http.NewRequest(http.MethodPost, httpServer.URL+"/v1/desktop/offer", nil)
	if err != nil {
		t.Fatalf("new offer: %v", err)
	}
	offerRequest.Header.Set("Authorization", "Bearer secret")
	httpOffer, err := http.DefaultClient.Do(offerRequest)
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	defer func() { _ = httpOffer.Body.Close() }()
	var offer offerResponse
	if err := json.NewDecoder(httpOffer.Body).Decode(&offer); err != nil {
		t.Fatalf("decode offer: %v", err)
	}

	video := make(chan []byte, 1)
	client, err := desktop.NewClient(desktop.ClientOptions{
		OnVideo: func(sample media.Sample) {
			select {
			case video <- append([]byte(nil), sample.Data...):
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Close() }()
	answer, err := client.Answer(webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  offer.Offer,
	})
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	body, _ := json.Marshal(answerRequest{SessionID: offer.SessionID, Answer: answer.SDP})
	answerHTTP, err := http.NewRequest(http.MethodPost, httpServer.URL+"/v1/desktop/answer", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new answer: %v", err)
	}
	answerHTTP.Header.Set("Authorization", "Bearer secret")
	answerHTTP.Header.Set("Content-Type", "application/json")
	answerResponse, err := http.DefaultClient.Do(answerHTTP)
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	_ = answerResponse.Body.Close()
	if answerResponse.StatusCode != http.StatusOK {
		t.Fatalf("answer status = %d, want 200", answerResponse.StatusCode)
	}

	select {
	case frame := <-video:
		if len(frame) == 0 {
			t.Fatal("received an empty H.264 sample")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for the dev host test pattern")
	}
}

func TestHostNativeScreenSourceProducesVideo(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("ScreenCaptureKit is macOS-specific")
	}
	if os.Getenv("ANYTTY_TEST_SCREEN_CAPTURE") != "1" {
		t.Skip("set ANYTTY_TEST_SCREEN_CAPTURE=1 to test live screen capture")
	}
	helper := "../../.artifacts/anytty-screen-capture"
	if info, err := os.Stat(helper); err != nil || info.Mode()&0o111 == 0 {
		t.Skip("build the ScreenCaptureKit helper with ./scripts/build-screen-capture.sh")
	}

	server := newHostServerWithOptions("secret", 320, 180, 30, "screen", false, helper)
	t.Cleanup(server.closeAll)
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)

	offerRequest, err := http.NewRequest(http.MethodPost, httpServer.URL+"/v1/desktop/offer", nil)
	if err != nil {
		t.Fatalf("new offer: %v", err)
	}
	offerRequest.Header.Set("Authorization", "Bearer secret")
	httpOffer, err := http.DefaultClient.Do(offerRequest)
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	defer func() { _ = httpOffer.Body.Close() }()
	var offer offerResponse
	if err := json.NewDecoder(httpOffer.Body).Decode(&offer); err != nil {
		t.Fatalf("decode offer: %v", err)
	}

	video := make(chan []byte, 1)
	client, err := desktop.NewClient(desktop.ClientOptions{
		OnVideo: func(sample media.Sample) {
			select {
			case video <- append([]byte(nil), sample.Data...):
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Close() }()
	answer, err := client.Answer(webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  offer.Offer,
	})
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	body, _ := json.Marshal(answerRequest{SessionID: offer.SessionID, Answer: answer.SDP})
	answerHTTP, err := http.NewRequest(http.MethodPost, httpServer.URL+"/v1/desktop/answer", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new answer: %v", err)
	}
	answerHTTP.Header.Set("Authorization", "Bearer secret")
	answerHTTP.Header.Set("Content-Type", "application/json")
	answerResponse, err := http.DefaultClient.Do(answerHTTP)
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	_ = answerResponse.Body.Close()
	if answerResponse.StatusCode != http.StatusOK {
		t.Fatalf("answer status = %d, want 200", answerResponse.StatusCode)
	}

	select {
	case frame := <-video:
		if len(frame) == 0 {
			t.Fatal("received an empty ScreenCaptureKit sample")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for ScreenCaptureKit H.264")
	}
}

func TestHostScreenSourceProducesVideo(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("screen capture is macOS-specific")
	}
	if os.Getenv("ANYTTY_TEST_SCREEN_CAPTURE") != "1" {
		t.Skip("set ANYTTY_TEST_SCREEN_CAPTURE=1 to test live screen capture")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	if err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-h", "encoder=h264_videotoolbox").Run(); err != nil {
		t.Skip("VideoToolbox encoder is unavailable")
	}

	server := newHostServerWithOptions("secret", 320, 180, 30, "ffmpeg-screen", false, "")
	t.Cleanup(server.closeAll)
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)

	offerRequest, err := http.NewRequest(http.MethodPost, httpServer.URL+"/v1/desktop/offer", nil)
	if err != nil {
		t.Fatalf("new offer: %v", err)
	}
	offerRequest.Header.Set("Authorization", "Bearer secret")
	httpOffer, err := http.DefaultClient.Do(offerRequest)
	if err != nil {
		t.Fatalf("offer: %v", err)
	}
	defer func() { _ = httpOffer.Body.Close() }()
	var offer offerResponse
	if err := json.NewDecoder(httpOffer.Body).Decode(&offer); err != nil {
		t.Fatalf("decode offer: %v", err)
	}

	video := make(chan []byte, 1)
	client, err := desktop.NewClient(desktop.ClientOptions{
		OnVideo: func(sample media.Sample) {
			select {
			case video <- append([]byte(nil), sample.Data...):
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	defer func() { _ = client.Close() }()
	answer, err := client.Answer(webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  offer.Offer,
	})
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	body, _ := json.Marshal(answerRequest{SessionID: offer.SessionID, Answer: answer.SDP})
	answerHTTP, err := http.NewRequest(http.MethodPost, httpServer.URL+"/v1/desktop/answer", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new answer: %v", err)
	}
	answerHTTP.Header.Set("Authorization", "Bearer secret")
	answerHTTP.Header.Set("Content-Type", "application/json")
	answerResponse, err := http.DefaultClient.Do(answerHTTP)
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	_ = answerResponse.Body.Close()
	if answerResponse.StatusCode != http.StatusOK {
		t.Fatalf("answer status = %d, want 200", answerResponse.StatusCode)
	}

	select {
	case frame := <-video:
		if len(frame) == 0 {
			t.Fatal("received an empty screen-capture sample")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for screen-capture H.264")
	}
}

func TestHostControlModeEnablesAndDisablesInput(t *testing.T) {
	server := newHostServer("secret", 320, 180, 30)
	if !server.control.Load() {
		t.Fatal("new host should default to control mode")
	}
	server.handleDesktopInput([]byte(`{"type":"control","mode":"viewOnly"}`))
	if server.control.Load() {
		t.Fatal("view-only control message did not disable input")
	}
	server.handleDesktopInput([]byte(`{"type":"pointer","x":0.5,"y":0.5,"down":true}`))
	if server.control.Load() {
		t.Fatal("pointer input changed the view-only state")
	}
	server.handleDesktopInput([]byte(`{"type":"control","mode":"control"}`))
	if !server.control.Load() {
		t.Fatal("control message did not re-enable input")
	}
}
