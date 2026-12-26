package live

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Leaderboard push (GL-ADR-055). Commerce's relay publishes a hint on
// BoardChannel whenever a gift or a closed window changes the gift
// leaderboards. Open leaderboard pages hold a board socket and refetch through
// the BFF when told: the frame carries no ranks, user ids or amounts, so the
// socket needs no ticket and leaks nothing; the data stays behind Commerce's
// authenticated API. Hints are coalesced per node to at most one per
// BoardEvery, so a gift spree costs every watcher one refetch per period.
const (
	BoardChannel = "rt:live:board"
	BoardEvery   = time.Second
	// MaxBoardWatchers bounds the board sockets of one node.
	MaxBoardWatchers = 10000
	boardQueue       = 4
)

var boardFrame = []byte(`{"type":"board"}`)

// ErrBoardFull: the node holds MaxBoardWatchers board sockets already.
var ErrBoardFull = errors.New("live: board watchers full")

type boardWatchers struct {
	mu    sync.Mutex
	set   map[chan []byte]struct{}
	dirty bool
}

func (b *boardWatchers) add() (chan []byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.set == nil {
		b.set = map[chan []byte]struct{}{}
	}
	if len(b.set) >= MaxBoardWatchers {
		return nil, ErrBoardFull
	}
	ch := make(chan []byte, boardQueue)
	b.set[ch] = struct{}{}
	return ch, nil
}

func (b *boardWatchers) remove(ch chan []byte) {
	b.mu.Lock()
	delete(b.set, ch)
	b.mu.Unlock()
}

// flush sends one hint to every watcher if a change arrived since the last
// flush. A watcher whose queue is full already has a hint pending.
func (b *boardWatchers) flush() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.dirty {
		return 0
	}
	b.dirty = false
	for ch := range b.set {
		select {
		case ch <- boardFrame:
		default:
		}
	}
	return len(b.set)
}

func (b *boardWatchers) mark() {
	b.mu.Lock()
	b.dirty = true
	b.mu.Unlock()
}

// BoardWatchers is the number of open board sockets on this node.
func (l *Lane) BoardWatchers() int {
	l.board.mu.Lock()
	defer l.board.mu.Unlock()
	return len(l.board.set)
}

// MarkBoard records a leaderboard change (the next flush sends the hint).
func (l *Lane) MarkBoard() { l.board.mark() }

// FlushBoard sends a pending hint now; it returns the watchers told.
func (l *Lane) FlushBoard() int { return l.board.flush() }

// RunBoard relays BoardChannel hints to the board sockets until ctx ends.
func (l *Lane) RunBoard(ctx context.Context) {
	sub := l.Redis.Subscribe(ctx, BoardChannel)
	defer func() { _ = sub.Close() }()
	tick := time.NewTicker(BoardEvery)
	defer tick.Stop()
	msgs := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-msgs:
			if !ok {
				return
			}
			l.MarkBoard()
		case <-tick.C:
			l.FlushBoard()
		}
	}
}

// ServeBoard holds one board socket: hints out, nothing in (a client frame
// closes it). It returns ErrBoardFull before accepting when the node is full.
func (l *Lane) ServeBoard(ctx context.Context, conn *websocket.Conn) {
	ch, err := l.board.add()
	if err != nil {
		_ = conn.Close(websocket.StatusTryAgainLater, "busy")
		return
	}
	defer l.board.remove(ch)
	conn.SetReadLimit(256)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer cancel()
		_, _, _ = conn.Read(ctx) // any frame, or the peer leaving, ends the socket
	}()
	hello := []byte(`{"type":"hello","scope":"board"}`)
	if err := l.write(ctx, conn, hello); err != nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			_ = conn.Close(websocket.StatusNormalClosure, "")
			return
		case f := <-ch:
			if err := l.write(ctx, conn, f); err != nil {
				return
			}
		}
	}
}

func (l *Lane) write(ctx context.Context, conn *websocket.Conn, f []byte) error {
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, f)
}
