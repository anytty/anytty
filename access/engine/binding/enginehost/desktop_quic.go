//go:build !js && !wasm

package enginehost

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log"
	"strings"
	"sync"
	"time"

	sharedtransport "github.com/anytty/anytty/shared/transport"
	quictransport "github.com/anytty/anytty/shared/transport/quic"
)

const (
	desktopQUICDialTimeout  = 800 * time.Millisecond
	desktopQUICAuthStreamID = "desktop-media-auth"
	desktopQUICAuthReplyOK  = "ok"
)

type desktopQUICMediaOffer struct {
	Type       string   `json:"type"`
	Addrs      []string `json:"addrs"`
	CertSHA256 string   `json:"certSha256"`
	Token      string   `json:"token"`
}

func (host *Host) maybeStartDesktopQUICUpgrade(done chan struct{}, raw []byte) {
	var offer desktopQUICMediaOffer
	if err := json.Unmarshal(raw, &offer); err != nil || offer.Type != "quicMediaOffer" {
		return
	}
	if len(offer.Addrs) == 0 || strings.TrimSpace(offer.CertSHA256) == "" || strings.TrimSpace(offer.Token) == "" {
		return
	}
	tokenBytes, err := base64.RawStdEncoding.DecodeString(strings.TrimSpace(offer.Token))
	if err != nil || len(tokenBytes) != 32 {
		return
	}
	go host.upgradeDesktopToQUIC(done, offer.Addrs, offer.CertSHA256, tokenBytes)
}

func (host *Host) upgradeDesktopToQUIC(done chan struct{}, addrs []string, certSHA256 string, token []byte) {
	host.desktop.mu.Lock()
	if host.desktop.done != done || host.desktop.quicSession != nil || host.desktop.streamCtx == nil {
		host.desktop.mu.Unlock()
		return
	}
	parentCtx := host.desktop.streamCtx
	frames := host.desktop.frames
	audio := host.desktop.audio
	host.desktop.mu.Unlock()

	dialCtx, cancel := context.WithTimeout(parentCtx, desktopQUICDialTimeout)
	defer cancel()

	sess, winnerAddr, err := dialFirstQUICCandidate(dialCtx, addrs, certSHA256)
	if err != nil {
		log.Printf("anytty desktop QUIC media upgrade unavailable (keeping session media): %v", err)
		return
	}

	authStream, err := sess.OpenStream(dialCtx, sharedtransport.StreamSpec{
		StreamID:     desktopQUICAuthStreamID,
		ResourceKind: "desktop",
	})
	if err != nil {
		_ = sess.Close()
		return
	}
	if err := authStream.Send(dialCtx, token); err != nil {
		_ = sess.Close()
		return
	}
	reply, err := authStream.Recv(dialCtx)
	if err != nil || string(reply) != desktopQUICAuthReplyOK {
		_ = sess.Close()
		return
	}
	_ = authStream.Close()

	quicMedia, err := sess.OpenMedia(dialCtx, sharedtransport.MediaSpec{
		Track: sharedtransport.MediaTrackVideo,
	})
	if err != nil {
		_ = sess.Close()
		return
	}

	if syncer, ok := quicMedia.(interface{ OnClockSync(func(t0, t1, t2 int64)) }); ok {
		syncer.OnClockSync(func(t0, t1, t2 int64) {
			host.applyDesktopClockSyncSample(t0, t1, t2)
		})
	}

	host.desktop.mu.Lock()
	if host.desktop.done != done || host.desktop.quicSession != nil {
		host.desktop.mu.Unlock()
		_ = quicMedia.Close()
		_ = sess.Close()
		return
	}
	host.desktop.quicSession = sess
	host.desktop.quicMedia = quicMedia
	host.desktop.quicActive.Store(true)
	host.desktop.mu.Unlock()

	log.Printf("anytty desktop media upgraded to QUIC addr=%s", winnerAddr)
	// Trigger an immediate QUIC clockSync probe so HUD RTT and transport offset
	// switch to the connected-UDP QUIC path right away.
	go host.sendDesktopClockSyncProbe()
	go host.readDesktopMediaFrames(parentCtx, done, quicMedia, frames, audio, false)
}

func dialFirstQUICCandidate(ctx context.Context, addrs []string, certSHA256 string) (*quictransport.Session, string, error) {
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type result struct {
		sess *quictransport.Session
		addr string
		err  error
	}
	results := make(chan result, len(addrs))
	var wg sync.WaitGroup
	for _, addr := range addrs {
		addr := strings.TrimSpace(addr)
		if addr == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := quictransport.DialPinnedContext(raceCtx, addr, certSHA256, nil)
			select {
			case results <- result{sess: s, addr: addr, err: err}:
			default:
				if s != nil {
					_ = s.Close()
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	var lastErr error
	var winner *quictransport.Session
	var winnerAddr string
	for res := range results {
		if res.err == nil && res.sess != nil {
			if winner == nil {
				winner = res.sess
				winnerAddr = res.addr
				cancel()
			} else {
				_ = res.sess.Close()
			}
		} else if res.err != nil {
			lastErr = res.err
		}
	}
	if winner != nil {
		return winner, winnerAddr, nil
	}
	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", context.DeadlineExceeded
}
