// Package origin probes the local LL-HLS origin the way a viewer reaches it:
// through the edge (Traefik, Host hls.localhost), with a playback grant, so a
// broadcast is LIVE only when the path viewers use actually serves media.
package origin

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/broadcast/internal/ports"
)

// Probe implements ports.Origin.
type Probe struct {
	// EdgeURL is the Traefik entrypoint (http://127.0.0.1); Host is the HLS vhost.
	EdgeURL string
	Host    string
	Client  *http.Client
}

// New builds a probe for http://127.0.0.1 + Host hls.localhost by default.
func New(edge, host string) *Probe {
	if edge == "" {
		edge = "http://127.0.0.1"
	}
	if host == "" {
		host = "hls.localhost"
	}
	return &Probe{EdgeURL: strings.TrimRight(edge, "/"), Host: host, Client: &http.Client{Timeout: 5 * time.Second}}
}

// Playable: the multivariant playlist answers 200 and lists a media playlist,
// then that media playlist answers 200 with at least one segment or part.
func (p *Probe) Playable(ctx context.Context, streamKey, grant string) (bool, error) {
	base := "/live/" + streamKey + "/"
	q := "?grant=" + url.QueryEscape(grant)
	body, status, err := p.get(ctx, base+"index.m3u8"+q)
	if err != nil {
		return false, err
	}
	if status != http.StatusOK || !strings.Contains(body, "#EXTM3U") {
		return false, nil
	}
	media := ""
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			media = line
			break
		}
	}
	if media == "" {
		return strings.Contains(body, "#EXTINF") || strings.Contains(body, "#EXT-X-PART"), nil
	}
	if i := strings.Index(media, "?"); i >= 0 {
		media = media[:i]
	}
	body, status, err = p.get(ctx, base+media+q)
	if err != nil {
		return false, err
	}
	return status == http.StatusOK && (strings.Contains(body, "#EXTINF") || strings.Contains(body, "#EXT-X-PART")), nil
}

// Playlist reads one playlist with a grant (the master builder).
func (p *Probe) Playlist(ctx context.Context, path, grant string) (string, int, error) {
	return p.get(ctx, path+"?grant="+url.QueryEscape(grant))
}

func (p *Probe) get(ctx context.Context, path string) (string, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.EdgeURL+path, nil)
	if err != nil {
		return "", 0, err
	}
	req.Host = p.Host
	resp, err := p.Client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("%w: origin: %v", ports.ErrUnavailable, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	return string(raw), resp.StatusCode, nil
}
