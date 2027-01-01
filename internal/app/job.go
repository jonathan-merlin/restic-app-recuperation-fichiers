package app

import (
	"context"
	"path/filepath"
	"time"

	"restaurateur-restic/internal/restic"
)

type job struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// Finished est envoyé à l'interface à la fin d'une copie.
type Finished struct {
	restic.Result
	Name   string `json:"nom"`    // nom du dossier créé
	Parent string `json:"parent"` // dossier qui le contient
}

// startJob garantit une seule copie à la fois.
func (s *Service) startJob(work func(context.Context, func(restic.Progress)) (restic.Result, string)) error {
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{cancel: cancel, done: make(chan struct{})}
	s.mu.Lock()
	if s.job != nil {
		s.mu.Unlock()
		cancel()
		return &restic.Error{Code: "occupe"}
	}
	s.job = j
	s.mu.Unlock()

	go func() {
		defer cancel()
		var last time.Time
		result, target := work(ctx, func(p restic.Progress) {
			if time.Since(last) > 100*time.Millisecond || p.Done == p.Total {
				last = time.Now()
				s.host.Emit("progression", p)
			}
		})
		end := Finished{Result: result}
		if target != "" {
			end.Name, end.Parent = filepath.Base(target), filepath.Dir(target)
		}
		s.mu.Lock()
		s.job = nil
		s.shown = target
		s.mu.Unlock()
		close(j.done)
		s.host.Emit("fin", end)
	}()
	return nil
}

// Cancel arrête la copie en cours ; l'événement « fin » suit.
func (s *Service) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job != nil {
		s.job.cancel()
	}
}
