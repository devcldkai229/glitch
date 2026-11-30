package live

import (
	"context"
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/broadcast/internal/domain/live"
)

// Renditions are the lower qualities MediaMTX encodes next to the source
// (deploy/mediamtx: ffmpeg on ready), published to live/<key>/<rendition>
// and sized by their short side, so a vertical broadcast stays vertical.
var Renditions = []string{"540p", "360p"}

func isRendition(s string) bool {
	for _, r := range Renditions {
		if s == r {
			return true
		}
	}
	return false
}

// splitPath turns live/<key> or live/<key>/<rendition> into its parts.
func splitPath(path string) (key, rendition string, ok bool) {
	rest, found := strings.CutPrefix(strings.Trim(path, "/"), "live/")
	if !found || rest == "" {
		return "", "", false
	}
	key, rendition, _ = strings.Cut(rest, "/")
	if key == "" || strings.Contains(rendition, "/") || (rendition != "" && !isRendition(rendition)) {
		return "", "", false
	}
	return key, rendition, true
}

// internalIP: the origin's own ffmpeg (inside the MediaMTX container) reads
// the source and publishes the renditions over loopback. Nothing outside the
// container can come from there.
func internalIP(ip string) bool {
	p := net.ParseIP(strings.TrimSpace(ip))
	return p != nil && p.IsLoopback()
}

var (
	reGroup = regexp.MustCompile(`GROUP-ID="([^"]+)"`)
	reAudio = regexp.MustCompile(`AUDIO="([^"]+)"`)
	reURI   = regexp.MustCompile(`URI="([^"]+)"`)
)

// MasterPlaylist is the multivariant playlist of a broadcast: the source and
// every rendition the origin serves right now, with their bandwidths, so the
// player adapts to the viewer's network. URIs carry no grant (the player adds
// its own to every request), so the edge may cache this for everyone.
func (s *Service) MasterPlaylist(ctx context.Context, streamKey string) (string, bool) {
	b, err := s.Store.GetByStreamKey(ctx, streamKey)
	if err != nil || !live.Watchable(b.State) {
		return "", false
	}
	grant, err := s.grant(b, uuid.Nil, s.now())
	if err != nil {
		return "", false
	}
	var head, media, streams []string
	variants := append([]string{""}, Renditions...)
	for _, v := range variants {
		path := "/live/" + streamKey + "/"
		if v != "" {
			path += v + "/"
		}
		body, status, err := s.Origin.Playlist(ctx, path+"index.m3u8", grant)
		if err != nil || status != http.StatusOK || !strings.Contains(body, "#EXTM3U") {
			if v == "" {
				return "", false // no source, no master
			}
			continue // that rendition is not up (yet)
		}
		tag, prefix := "src", ""
		if v != "" {
			tag, prefix = v, v+"/"
		}
		lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
		for i := 0; i < len(lines); i++ {
			l := strings.TrimSpace(lines[i])
			switch {
			case strings.HasPrefix(l, "#EXT-X-VERSION") || strings.HasPrefix(l, "#EXT-X-INDEPENDENT-SEGMENTS"):
				if v == "" {
					head = append(head, l)
				}
			case strings.HasPrefix(l, "#EXT-X-MEDIA:"):
				l = reGroup.ReplaceAllString(l, `GROUP-ID="${1}_`+tag+`"`)
				l = reURI.ReplaceAllStringFunc(l, func(m string) string {
					u := reURI.FindStringSubmatch(m)[1]
					return `URI="` + prefix + stripQuery(u) + `"`
				})
				media = append(media, l)
			case strings.HasPrefix(l, "#EXT-X-STREAM-INF:"):
				l = reAudio.ReplaceAllString(l, `AUDIO="${1}_`+tag+`"`)
				for i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "#") {
					i++
				}
				if i+1 < len(lines) {
					i++
					streams = append(streams, l, prefix+stripQuery(strings.TrimSpace(lines[i])))
				}
			}
		}
	}
	out := append([]string{"#EXTM3U"}, head...)
	out = append(out, media...)
	out = append(out, streams...)
	return strings.Join(out, "\n") + "\n", true
}

func stripQuery(u string) string {
	if i := strings.Index(u, "?"); i >= 0 {
		return u[:i]
	}
	return u
}
