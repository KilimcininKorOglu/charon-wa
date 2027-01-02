package handler

import (
	"net/http"
	"testing"
	"time"

	"charon/internal/helper"
)

// fastest returns the shortest of three runs, because other work on the machine
// only makes a run longer.
func fastest(run func()) time.Duration {
	best := time.Hour
	for range 3 {
		start := time.Now()
		run()
		best = min(best, time.Since(start))
	}
	return best
}

// Without an account a person must not find out which usernames exist or which
// accounts are locked. The answers are equal, so their time must be too: each
// failed login takes at least most of the time of a password check.
func TestEveryFailedLoginTakesThePasswordCheck(t *testing.T) {
	useAuditData(t)
	hash, err := helper.HashPassword("right-pw")
	if err != nil {
		t.Fatal(err)
	}
	measureCheck := func() time.Duration {
		return fastest(func() {
			if helper.VerifyPassword(hash, "wrong-pw") == nil {
				t.Error("the wrong password is accepted")
			}
		})
	}
	check := measureCheck()

	for _, username := range []string{"nobody", "locked", "inactive"} {
		body := `{"username":"` + username + `","password":"wrong-pw"}`
		took := fastest(func() {
			if rec := (auditCall{handle: LoginUser, body: body}).send(t, false, "test"); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s: answer = %d, want 401", username, rec.Code)
			}
		})
		// The machine can be busy during one measurement and idle during the next.
		check = min(check, measureCheck())
		if took < check*3/4 {
			t.Errorf("%s: the login took %v, a password check takes %v", username, took, check)
		}
	}
}
