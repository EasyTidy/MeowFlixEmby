package ui

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"sync"
	"time"
)

// The settings page is reachable only through a login link minted by the
// tray menu or by double-clicking meowflix.exe (see internal/instance). A
// link carries a one-time ticket; redeeming it sets a session cookie.
//
// A separate process (the double-clicked exe) obtains a link by presenting
// the launch key, which the daemon writes to a file next to the config. Anyone
// who can read that file can also read the config itself, so it adds no new
// trust boundary.

const (
	sessionCookie = "meowflix_session"
	ticketTTL     = 2 * time.Minute
	sessionTTL    = 12 * time.Hour
	maxSessions   = 32
)

// Auth holds the launch key, pending tickets and live sessions. It outlives
// individual servers, so changing ui.listen does not log the page out.
type Auth struct {
	key string

	mu       sync.Mutex
	tickets  map[string]time.Time // ticket -> expiry
	sessions map[string]time.Time // session -> expiry
}

// NewAuth creates an Auth with a fresh random launch key.
func NewAuth() *Auth {
	return &Auth{key: randomToken(), tickets: map[string]time.Time{}, sessions: map[string]time.Time{}}
}

// Key is the launch key another local process presents to /api/launch.
func (a *Auth) Key() string { return a.key }

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("ui: crypto/rand failed: " + err.Error())
	}
	return hex.EncodeToString(b)
}

func (a *Auth) checkKey(k string) bool {
	return k != "" && subtle.ConstantTimeCompare([]byte(k), []byte(a.key)) == 1
}

func (a *Auth) newTicket() string {
	t := randomToken()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pruneLocked()
	a.tickets[t] = time.Now().Add(ticketTTL)
	return t
}

// redeem consumes a ticket and returns a new session id.
func (a *Auth) redeem(ticket string) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.tickets[ticket]
	delete(a.tickets, ticket)
	if !ok || time.Now().After(exp) {
		return "", false
	}
	a.pruneLocked()
	for len(a.sessions) >= maxSessions {
		a.dropOldestLocked()
	}
	s := randomToken()
	a.sessions[s] = time.Now().Add(sessionTTL)
	return s, true
}

func (a *Auth) validSession(id string) bool {
	if id == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[id]
	if !ok || time.Now().After(exp) {
		delete(a.sessions, id)
		return false
	}
	a.sessions[id] = time.Now().Add(sessionTTL) // sliding expiry
	return true
}

func (a *Auth) pruneLocked() {
	now := time.Now()
	for t, exp := range a.tickets {
		if now.After(exp) {
			delete(a.tickets, t)
		}
	}
	for s, exp := range a.sessions {
		if now.After(exp) {
			delete(a.sessions, s)
		}
	}
}

func (a *Auth) dropOldestLocked() {
	var oldest string
	var at time.Time
	for s, exp := range a.sessions {
		if oldest == "" || exp.Before(at) {
			oldest, at = s, exp
		}
	}
	delete(a.sessions, oldest)
}
