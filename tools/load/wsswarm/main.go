// wsswarm: a light load generator for the GLITCH Live lane (local only).
// Each simulated viewer takes a ticket from Broadcast Control (through
// Traefik, with one of the demo tokens), opens the lane WebSocket and stays
// connected; -senders of them chat every -every. It reports the chat
// delivery latency (send -> arrival at every other viewer) as percentiles.
//
//	go run . -viewers 5000 -senders 20 -hold 60s
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

type token struct {
	Email string `json:"email"`
	Token string `json:"token"`
}

type room struct {
	ID string `json:"id"`
}

type stats struct {
	// steady is set once every socket is connected: delivery samples taken
	// before (during the ramp) are not counted.
	steady    atomic.Bool
	mu        sync.Mutex
	delivery  []int64 // microseconds
	connect   []int64
	received  atomic.Int64
	sent      atomic.Int64
	batches   atomic.Int64
	errors    atomic.Int64
	connected atomic.Int64
}

func (s *stats) add(dst *[]int64, v int64) {
	s.mu.Lock()
	*dst = append(*dst, v)
	s.mu.Unlock()
}

func pct(v []int64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	i := int(float64(len(v)-1) * p)
	return float64(v[i]) / 1000
}

func main() {
	dir := flag.String("dir", `E:\glitch-tools\load`, "tokens.json / rooms.json folder")
	viewers := flag.Int("viewers", 1000, "sockets to open")
	senders := flag.Int("senders", 20, "sockets that chat")
	every := flag.Duration("every", 2*time.Second, "chat interval per sender")
	hold := flag.Duration("hold", 60*time.Second, "how long every socket stays")
	rate := flag.Int("rate", 200, "new sockets per second (ramp)")
	edge := flag.String("edge", "127.0.0.1:80", "Traefik address for the ticket call")
	out := flag.String("out", "", "write the summary JSON here")
	lane := flag.String("lane", "", "override the lane WebSocket URL from the ticket (e.g. ws://glitch-live-lane:8095/live/ws)")
	flag.Parse()

	var toks []token
	var rooms []room
	mustRead(filepath.Join(*dir, "tokens.json"), &toks)
	mustRead(filepath.Join(*dir, "rooms.json"), &rooms)
	if len(toks) == 0 || len(rooms) == 0 {
		log.Fatal("wsswarm: no tokens or rooms")
	}
	client := &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 256,
		DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext}}
	st := &stats{}
	ctx, cancel := context.WithTimeout(context.Background(), *hold+time.Duration(*viewers / *rate + 30)*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	tick := time.NewTicker(time.Second / time.Duration(*rate))
	defer tick.Stop()
	start := time.Now()
	for i := 0; i < *viewers; i++ {
		<-tick.C
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			viewer(ctx, client, *edge, *lane, toks[i%len(toks)], rooms[i%len(rooms)], i < *senders, *every, *hold, st)
		}(i)
	}
	time.AfterFunc(3*time.Second, func() { st.steady.Store(true) }) // the last sockets settle first
	wg.Wait()
	sort.Slice(st.delivery, func(a, b int) bool { return st.delivery[a] < st.delivery[b] })
	sort.Slice(st.connect, func(a, b int) bool { return st.connect[a] < st.connect[b] })
	elapsed := time.Since(start).Seconds()
	sum := map[string]any{
		"viewers": *viewers, "senders": *senders, "rooms": len(rooms),
		"connected_peak": st.connected.Load(), "errors": st.errors.Load(),
		"sent": st.sent.Load(), "received": st.received.Load(), "batches": st.batches.Load(),
		"received_per_s": float64(st.received.Load()) / elapsed,
		"delivery_ms":    map[string]float64{"p50": pct(st.delivery, .5), "p90": pct(st.delivery, .9), "p95": pct(st.delivery, .95), "p99": pct(st.delivery, .99), "max": pct(st.delivery, 1)},
		"connect_ms":     map[string]float64{"p50": pct(st.connect, .5), "p95": pct(st.connect, .95), "p99": pct(st.connect, .99)},
	}
	raw, _ := json.MarshalIndent(sum, "", "  ")
	fmt.Println(string(raw))
	if *out != "" {
		_ = os.WriteFile(*out, raw, 0o644)
	}
}

// localhostClient resolves *.localhost to 127.0.0.1 (as browsers do), so a
// ticket's ws://live.localhost/... goes through the local Traefik edge.
var localhostClient = &http.Client{Transport: &http.Transport{
	DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err == nil && strings.HasSuffix(host, ".localhost") {
			addr = net.JoinHostPort("127.0.0.1", port)
		}
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, addr)
	},
	MaxIdleConnsPerHost: 1024,
}}

func mustRead(path string, v any) {
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("wsswarm: %v", err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		log.Fatalf("wsswarm: %s: %v", path, err)
	}
}

func ticket(ctx context.Context, c *http.Client, edge string, t token, r room) (string, string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+edge+"/broadcast/v1/broadcasts/"+r.ID+"/ticket", nil)
	req.Host = "api.localhost"
	req.Header.Set("Authorization", "Bearer "+t.Token)
	resp, err := c.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("ticket %d", resp.StatusCode)
	}
	var j struct {
		Ticket string `json:"ticket"`
		WSURL  string `json:"ws_url"`
	}
	if err := json.Unmarshal(body, &j); err != nil {
		return "", "", err
	}
	return j.Ticket, j.WSURL, nil
}

func viewer(ctx context.Context, c *http.Client, edge, lane string, t token, r room, sender bool, every, hold time.Duration, st *stats) {
	tk, wsURL, err := ticket(ctx, c, edge, t, r)
	if err != nil {
		st.errors.Add(1)
		return
	}
	if lane != "" {
		wsURL = lane
	}
	began := time.Now()
	conn, _, err := websocket.Dial(ctx, wsURL+"?ticket="+url.QueryEscape(tk), &websocket.DialOptions{HTTPClient: localhostClient})
	if err != nil {
		st.errors.Add(1)
		return
	}
	conn.SetReadLimit(1 << 20)
	defer conn.CloseNow()
	st.add(&st.connect, time.Since(began).Microseconds())
	st.connected.Add(1)
	defer st.connected.Add(-1)
	life, stop := context.WithTimeout(ctx, hold)
	defer stop()
	if sender {
		go func() {
			tk := time.NewTicker(every)
			defer tk.Stop()
			for {
				select {
				case <-life.Done():
					return
				case <-tk.C:
					msg, _ := json.Marshal(map[string]string{"type": "chat", "text": "lt:" + strconv.FormatInt(time.Now().UnixMicro(), 10)})
					if conn.Write(life, websocket.MessageText, msg) == nil {
						st.sent.Add(1)
					}
				}
			}
		}()
	}
	var local []int64
	defer func() {
		st.mu.Lock()
		st.delivery = append(st.delivery, local...)
		st.mu.Unlock()
	}()
	for {
		_, raw, err := conn.Read(life)
		if err != nil {
			return
		}
		now := time.Now().UnixMicro()
		if bytes.HasPrefix(raw, []byte(`{"type":"batch"`)) {
			st.batches.Add(1)
			var b struct {
				Frames []json.RawMessage `json:"frames"`
			}
			if json.Unmarshal(raw, &b) == nil {
				for _, f := range b.Frames {
					frame(f, now, st, &local)
				}
			}
			continue
		}
		frame(raw, now, st, &local)
	}
}

func frame(raw []byte, now int64, st *stats, local *[]int64) {
	if !bytes.Contains(raw, []byte(`"lt:`)) {
		return
	}
	var f struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &f) != nil || f.Type != "chat" || !strings.HasPrefix(f.Text, "lt:") {
		return
	}
	if sent, err := strconv.ParseInt(f.Text[3:], 10, 64); err == nil {
		st.received.Add(1)
		if st.steady.Load() {
			*local = append(*local, now-sent)
		}
	}
}
