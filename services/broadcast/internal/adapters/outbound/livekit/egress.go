// Package livekit calls the LiveKit Egress API (Twirp JSON over HTTP) with
// a short-lived server token: RoomComposite of the stage → RTMP to the local
// origin. Local-only by construction (the URL is the loopback SFU).
package livekit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"
)

// Egress implements ports.Egress.
type Egress struct {
	BaseURL string // http://127.0.0.1:7880
	Key     string
	Secret  string
	Client  *http.Client
}

// New validates the config: a loopback LiveKit only.
func New(base, key, secret string) (*Egress, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || key == "" || secret == "" {
		return nil, fmt.Errorf("livekit: LIVEKIT_API_URL / KEY / SECRET required")
	}
	switch u.Hostname() {
	case "127.0.0.1", "localhost", "::1", "livekit", "glitch-livekit":
	default:
		return nil, fmt.Errorf("livekit: %q is not the local SFU", u.Hostname())
	}
	return &Egress{BaseURL: strings.TrimRight(base, "/"), Key: key, Secret: secret, Client: &http.Client{Timeout: 15 * time.Second}}, nil
}

func (e *Egress) token() (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss": e.Key, "nbf": now.Add(-5 * time.Second).Unix(), "exp": now.Add(time.Minute).Unix(),
		"video": map[string]any{"roomRecord": true},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(e.Secret))
}

func (e *Egress) call(ctx context.Context, method string, in, out any) error {
	tok, err := e.token()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.BaseURL+"/twirp/livekit.Egress/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.Client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: egress: %v", ports.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		var tw struct {
			Code string `json:"code"`
			Msg  string `json:"msg"`
		}
		_ = json.Unmarshal(raw, &tw)
		return fmt.Errorf("%w: egress %s: %d %s %s", ports.ErrUnavailable, method, resp.StatusCode, tw.Code, tw.Msg)
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

type egressInfo struct {
	EgressID string `json:"egress_id"`
	Status   any    `json:"status"`
	Error    string `json:"error"`
}

// status normalizes the enum (Twirp JSON may send the name or the number).
func (i egressInfo) status() ports.EgressStatus {
	s := fmt.Sprint(i.Status)
	out := ports.EgressStatus{ID: i.EgressID, Error: i.Error}
	switch s {
	case "EGRESS_STARTING", "EGRESS_ACTIVE", "0", "1", "<nil>", "":
		out.Active = true
	default: // ENDING, COMPLETE, FAILED, ABORTED, LIMIT_REACHED
		out.Ended = true
	}
	return out
}

// LiveEncoding is the composite's encoder setup. The presets key-frame every
// ~4 s, and MediaMTX can only cut an HLS segment on a key frame: 4 s segments
// put viewers ~8-10 s behind. One key frame per second gives 1 s segments
// (LL-HLS parts of ~200 ms in between) at a small bitrate cost.
var LiveEncoding = map[string]any{
	"width": 1280, "height": 720, "framerate": 30, "video_codec": "H264_MAIN", "video_bitrate": 3000,
	"audio_codec": "AAC", "audio_bitrate": 128, "key_frame_interval": 1.0,
}

// encoding is LiveEncoding, turned for a vertical broadcast (9:16).
func encoding(portrait bool) map[string]any {
	out := make(map[string]any, len(LiveEncoding))
	for k, v := range LiveEncoding {
		out[k] = v
	}
	if portrait {
		out["width"], out["height"] = LiveEncoding["height"], LiveEncoding["width"]
	}
	return out
}

// StartComposite composites the stage room and pushes RTMP to rtmpURL.
func (e *Egress) StartComposite(ctx context.Context, room, rtmpURL, layout string, portrait bool) (string, error) {
	var info egressInfo
	err := e.call(ctx, "StartRoomCompositeEgress", map[string]any{
		"room_name": room, "layout": layout, "advanced": encoding(portrait),
		"stream_outputs": []map[string]any{{"protocol": "RTMP", "urls": []string{rtmpURL}}},
	}, &info)
	if err != nil {
		return "", err
	}
	return info.EgressID, nil
}

// Stop ends a composite (idempotent from the caller's view).
func (e *Egress) Stop(ctx context.Context, egressID string) error {
	if egressID == "" {
		return nil
	}
	err := e.call(ctx, "StopEgress", map[string]any{"egress_id": egressID}, nil)
	if err != nil && strings.Contains(err.Error(), "failed_precondition") {
		return nil // already stopped
	}
	return err
}

// Status lists one egress.
func (e *Egress) Status(ctx context.Context, egressID string) (ports.EgressStatus, error) {
	var resp struct {
		Items []egressInfo `json:"items"`
	}
	if err := e.call(ctx, "ListEgress", map[string]any{"egress_id": egressID}, &resp); err != nil {
		return ports.EgressStatus{}, err
	}
	if len(resp.Items) == 0 {
		return ports.EgressStatus{ID: egressID, Ended: true, Error: "not found"}, nil
	}
	return resp.Items[0].status(), nil
}
