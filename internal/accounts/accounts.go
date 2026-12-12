package accounts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

const (
	MinPassword = 8
	MaxPassword = 72
	MaxUsername = 64
)

var (
	ErrBadLogin      = errors.New("wrong username or password")
	ErrShortPassword = errors.New("use at least 8 characters for the password")
	ErrLongPassword  = errors.New("use at most 72 characters for the password")
	ErrBadUsername   = errors.New("pick a username of up to 64 characters, without spaces at the ends")
	ErrClosed        = store.ErrUsersExist
	ErrNotFound      = store.ErrNotFound
)

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Admin    bool   `json:"admin"`
	Epoch    int    `json:"-"`
}

type Service struct {
	store *store.Store
	dummy []byte
}

func New(st *store.Store) *Service {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("not a real password"), bcrypt.DefaultCost)
	return &Service{store: st, dummy: dummy}
}

func (s *Service) NeedsSignup(ctx context.Context) (bool, error) {
	n, err := s.store.CountUsers(ctx)
	return n == 0, err
}

func (s *Service) SignupFirst(ctx context.Context, username, password string) (User, error) {
	row, err := newOwner(username, password)
	if err != nil {
		return User{}, err
	}
	if err := s.store.CreateFirstUser(ctx, row); err != nil {
		return User{}, err
	}
	return toUser(row), nil
}

func (s *Service) Authenticate(ctx context.Context, username, password string) (User, error) {
	row, err := s.store.UserByName(ctx, strings.TrimSpace(username))
	if errors.Is(err, store.ErrNotFound) {
		bcrypt.CompareHashAndPassword(s.dummy, []byte(password))
		return User{}, ErrBadLogin
	}
	if err != nil {
		return User{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(row.PasswordHash), []byte(password)) != nil {
		return User{}, ErrBadLogin
	}
	return toUser(row), nil
}

func (s *Service) Get(ctx context.Context, id string) (User, error) {
	row, err := s.store.UserByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	return toUser(row), nil
}

func newOwner(username, password string) (store.UserRow, error) {
	username = strings.TrimSpace(username)
	if username == "" || utf8.RuneCountInString(username) > MaxUsername {
		return store.UserRow{}, ErrBadUsername
	}
	if utf8.RuneCountInString(password) < MinPassword {
		return store.UserRow{}, ErrShortPassword
	}
	if len(password) > MaxPassword {
		return store.UserRow{}, ErrLongPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return store.UserRow{}, err
	}
	b := make([]byte, 10)
	rand.Read(b)
	return store.UserRow{ID: "u_" + hex.EncodeToString(b), Username: username, PasswordHash: string(hash), Admin: true}, nil
}

func toUser(r store.UserRow) User {
	return User{ID: r.ID, Username: r.Username, Admin: r.Admin, Epoch: r.SessionEpoch}
}

func (s *Service) List(ctx context.Context) ([]User, error) {
	rows, err := s.store.Users(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]User, 0, len(rows))
	for _, r := range rows {
		out = append(out, toUser(r))
	}
	return out, nil
}

func (s *Service) ResetPassword(ctx context.Context, username string) (string, error) {
	row, err := s.store.UserByName(ctx, strings.TrimSpace(username))
	if err != nil {
		return "", err
	}
	password := readablePassword()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	if err := s.store.SetPassword(ctx, row.ID, string(hash)); err != nil {
		return "", err
	}
	return password, nil
}

const passwordAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func readablePassword() string {
	b := make([]byte, 16)
	rand.Read(b)
	var sb strings.Builder
	for i, v := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(passwordAlphabet[int(v)%len(passwordAlphabet)])
	}
	return sb.String()
}
