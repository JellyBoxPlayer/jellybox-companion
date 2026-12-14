package devices

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

const (
	CodeTTL     = 10 * time.Minute
	tokenPrefix = "jbxd_"
	codeChars   = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	codeLen     = 6
	maxPending  = 64
	maxName     = 80
	touchEvery  = time.Hour
)

var (
	ErrUnknownCode = errors.New("this code is wrong or has expired")
	ErrExpired     = errors.New("the pairing request has expired")
	ErrBusy        = errors.New("too many devices are waiting to be approved")
	ErrBadName     = errors.New("the device needs a name")
	ErrNotFound    = store.ErrNotFound
)

type Device struct {
	ID        string    `json:"id"`
	UserID    string    `json:"-"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen"`
}

type Request struct {
	ID      string    `json:"id"`
	Code    string    `json:"code"`
	Secret  string    `json:"secret"`
	Expires time.Time `json:"expires_at"`
}

type pending struct {
	code    string
	name    string
	secret  []byte
	expires time.Time
	token   string
}

type Service struct {
	store *store.Store
	now   func() time.Time

	mu      sync.Mutex
	pending map[string]*pending
}

func New(st *store.Store) *Service {
	return &Service{store: st, now: time.Now, pending: map[string]*pending{}}
}

func (s *Service) Start(name string) (Request, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Request{}, ErrBadName
	}
	if utf8.RuneCountInString(name) > maxName {
		name = string([]rune(name)[:maxName])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purge()
	if len(s.pending) >= maxPending {
		return Request{}, ErrBusy
	}
	code := s.freeCode()
	secret := randomString(24)
	r := Request{ID: "p_" + randomHex(10), Code: code, Secret: secret, Expires: s.now().Add(CodeTTL)}
	s.pending[r.ID] = &pending{code: code, name: name, secret: hash(secret), expires: r.Expires}
	return r, nil
}

func (s *Service) Poll(id, secret string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.pending[id]
	if !ok || subtle.ConstantTimeCompare(p.secret, hash(secret)) != 1 {
		return "", ErrExpired
	}
	if p.token != "" {
		delete(s.pending, id)
		return p.token, nil
	}
	if s.now().After(p.expires) {
		delete(s.pending, id)
		return "", ErrExpired
	}
	return "", nil
}

func (s *Service) Lookup(code string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, p := s.byCode(code)
	if p == nil {
		return "", ErrUnknownCode
	}
	return p.name, nil
}

func (s *Service) Approve(ctx context.Context, userID, code string) (Device, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, p := s.byCode(code)
	if p == nil {
		return Device{}, ErrUnknownCode
	}
	token := tokenPrefix + randomString(32)
	row := store.DeviceRow{ID: "d_" + randomHex(10), UserID: userID, Name: p.name, TokenHash: hex.EncodeToString(hash(token))}
	if err := s.store.AddDevice(ctx, row); err != nil {
		return Device{}, err
	}
	p.token = token
	p.code = ""
	p.expires = s.now().Add(CodeTTL)
	now := s.now()
	return Device{ID: row.ID, UserID: userID, Name: p.name, CreatedAt: now, LastSeen: now}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (Device, error) {
	if !strings.HasPrefix(token, tokenPrefix) {
		return Device{}, ErrNotFound
	}
	row, err := s.store.DeviceByToken(ctx, hex.EncodeToString(hash(token)))
	if err != nil {
		return Device{}, err
	}
	if s.now().Sub(row.LastSeen) > touchEvery {
		s.store.TouchDevice(ctx, row.ID)
	}
	return toDevice(row), nil
}

func (s *Service) List(ctx context.Context, userID string) ([]Device, error) {
	rows, err := s.store.Devices(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(rows))
	for _, r := range rows {
		out = append(out, toDevice(r))
	}
	return out, nil
}

func (s *Service) Remove(ctx context.Context, userID, id string) error {
	return s.store.DeleteDevice(ctx, userID, id)
}

func (s *Service) byCode(code string) (string, *pending) {
	code = NormalizeCode(code)
	if len(code) != codeLen {
		return "", nil
	}
	now := s.now()
	for id, p := range s.pending {
		if p.code != "" && subtle.ConstantTimeCompare([]byte(p.code), []byte(code)) == 1 && now.Before(p.expires) {
			return id, p
		}
	}
	return "", nil
}

func (s *Service) purge() {
	now := s.now()
	for id, p := range s.pending {
		if now.After(p.expires) {
			delete(s.pending, id)
		}
	}
}

func (s *Service) freeCode() string {
	for {
		code := randomCode()
		if id, _ := s.byCode(code); id == "" {
			return code
		}
	}
}

func NormalizeCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(code) {
		if strings.ContainsRune(codeChars, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func randomCode() string {
	b := make([]byte, codeLen)
	rand.Read(b)
	for i := range b {
		b[i] = codeChars[int(b[i])%len(codeChars)]
	}
	return string(b)
}

func randomString(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func hash(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func toDevice(r store.DeviceRow) Device {
	return Device{ID: r.ID, UserID: r.UserID, Name: r.Name, CreatedAt: r.CreatedAt, LastSeen: r.LastSeen}
}
