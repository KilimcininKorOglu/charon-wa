package helper

import (
	"errors"
	"io"
	"sync"
)

// ErrMediaBusy reports that the downloaded files in memory reached the limit. The
// same download can succeed when other sends have ended.
var ErrMediaBusy = errors.New("too many downloaded files are in memory")

// mediaBudget limits the downloaded files that all requests together keep in memory.
type mediaBudget struct {
	maxTotal, maxPerUser int64

	mu     sync.Mutex
	total  int64
	byUser map[int64]int64
}

func newMediaBudget(maxTotal, maxPerUser int64) *mediaBudget {
	return &mediaBudget{maxTotal: maxTotal, maxPerUser: maxPerUser, byUser: map[int64]int64{}}
}

// One user can hold one file of the largest size, and never the memory of all. The
// extra byte shows that a file is too large, which another attempt does not change.
var downloads = newMediaBudget(2*(maxDownloadSize+1), maxDownloadSize+1)

// MediaReservation is the part of the budget that one request uses.
type MediaReservation struct {
	budget *mediaBudget
	user   int64
	taken  int64
}

// ReserveMedia starts a reservation for the user. It grows while a file arrives.
// Call Release when the request no longer needs the file.
func ReserveMedia(user int64) *MediaReservation {
	return &MediaReservation{budget: downloads, user: user}
}

// take adds n bytes, or returns ErrMediaBusy when they exceed a limit.
func (r *MediaReservation) take(n int64) error {
	b := r.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.total+n > b.maxTotal || b.byUser[r.user]+n > b.maxPerUser {
		return ErrMediaBusy
	}
	b.total += n
	b.byUser[r.user] += n
	r.taken += n
	return nil
}

// Release gives the memory of the request back.
func (r *MediaReservation) Release() {
	b := r.budget
	b.mu.Lock()
	defer b.mu.Unlock()
	b.total -= r.taken
	b.byUser[r.user] -= r.taken
	if b.byUser[r.user] == 0 {
		delete(b.byUser, r.user)
	}
	r.taken = 0
}

// reservingReader takes the bytes that it reads from the reservation.
type reservingReader struct {
	source      io.Reader
	reservation *MediaReservation
}

func (r reservingReader) Read(p []byte) (int, error) {
	n, err := r.source.Read(p)
	if n > 0 {
		if busy := r.reservation.take(int64(n)); busy != nil {
			return 0, busy
		}
	}
	return n, err
}
