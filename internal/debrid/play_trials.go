package debrid

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/braedonsaunders/ether/internal/core"
)

type playTrialsKey struct{}

type playTrials struct {
	mu   sync.Mutex
	adds []*playTrial
}

type playTrial struct {
	owner  *playTrials
	svc    *Service
	entry  *entry
	p      Payload
	mu     sync.Mutex
	reused bool
}

// TrackPlayTrials records account items created during preparation of one
// Play. After rejecting or closing candidates, call finish with the winner.
func TrackPlayTrials(ctx context.Context) (context.Context, func([]byte, core.MediaSource)) {
	trials := new(playTrials)
	return context.WithValue(ctx, playTrialsKey{}, trials), func(keep []byte, source core.MediaSource) {
		winner, _ := DecodePayload(keep)
		if route, ok := source.(interface{ playTrialPayload() Payload }); ok {
			winner = route.playTrialPayload()
		}
		trials.mu.Lock()
		adds := trials.adds
		trials.adds = nil
		trials.mu.Unlock()
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, trial := range adds {
			trial.finish(cleanup, winner)
		}
	}
}

func (s *httpSource) playTrialPayload() Payload {
	p, _ := s.f.payload()
	return p
}

func (s *Service) trackPlayTrial(ctx context.Context, e *entry, p Payload) bool {
	owner, _ := ctx.Value(playTrialsKey{}).(*playTrials)
	if owner == nil || p.TorrentID == "" {
		return false
	}
	trial := &playTrial{owner: owner, svc: s, entry: e, p: p}
	key := leaseKey{p.Provider, p.TorrentID}
	owner.mu.Lock()
	defer owner.mu.Unlock()
	if _, exists := s.playTrials.LoadOrStore(key, trial); exists {
		return false
	}
	owner.adds = append(owner.adds, trial)
	return true
}

func (s *Service) reusePlayTrial(ctx context.Context, p Payload) {
	owner, _ := ctx.Value(playTrialsKey{}).(*playTrials)
	if pending, ok := s.playTrials.Load(leaseKey{p.Provider, p.TorrentID}); ok {
		trial := pending.(*playTrial)
		if trial.owner != owner {
			trial.mu.Lock()
			trial.reused = true
			trial.mu.Unlock()
		}
	}
}

func (t *playTrial) finish(ctx context.Context, winner Payload) {
	p, s, e := t.p, t.svc, t.entry
	defer s.playTrials.Delete(leaseKey{p.Provider, p.TorrentID})
	if p.Provider == winner.Provider && p.TorrentID == winner.TorrentID {
		return
	}
	if s.entryByID(p.Provider) != e || e.blocked(s.now()) != nil || e.acquire(ctx) != nil {
		return
	}
	defer e.release()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.reused {
		return
	}
	if mayRemove := s.mayRemove(p.Provider); mayRemove != nil && !mayRemove(ctx, p.TorrentID) {
		return
	}
	err := e.p.Remove(ctx, p.TorrentID)
	s.observe(e, err)
	if err != nil && !errors.Is(err, ErrGone) {
		s.log.Debug("debrid: rejected Play trial retained", "provider", p.Provider)
		return
	}
	if e.api != nil {
		key := answerKey{hash: p.InfoHash}
		if a := e.api.answer(ctx, key, e.api.now()); a.torrentID == p.TorrentID {
			e.api.writeAnswer(ctx, key, learnedAnswer{}, e.api.now())
		}
	}
	if s.db != nil {
		_, _ = s.db.ExecContext(ctx, `UPDATE debrid_torrents SET torrent_id = '' WHERE provider_id = ? AND info_hash = ? AND torrent_id = ?`,
			p.Provider, p.InfoHash, p.TorrentID)
		var raw string
		if err := s.db.QueryRowContext(ctx, "SELECT payload FROM debrid_payloads WHERE release_key = ?", p.Key).Scan(&raw); err == nil {
			stored, err := DecodePayload([]byte(raw))
			if err == nil && stored.Provider == p.Provider && stored.TorrentID == p.TorrentID {
				_, _ = s.db.ExecContext(ctx, "DELETE FROM debrid_payloads WHERE release_key = ? AND payload = ?", p.Key, raw)
			}
		}
	}
}
