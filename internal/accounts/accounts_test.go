package accounts

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

func newService(t *testing.T) *Service {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(st)
}

func TestFirstSignupOnlyOnce(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	if need, _ := s.NeedsSignup(ctx); !need {
		t.Fatal("a fresh companion needs a signup")
	}
	u, err := s.SignupFirst(ctx, " alex ", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if u.Username != "alex" || !u.Admin {
		t.Fatalf("user = %+v", u)
	}
	if _, err := s.SignupFirst(ctx, "eve", "password123"); !errors.Is(err, ErrClosed) {
		t.Fatalf("second signup err = %v", err)
	}
	if need, _ := s.NeedsSignup(ctx); need {
		t.Fatal("signup should be closed")
	}
}

func TestConcurrentFirstSignupsCreateOneAccount(t *testing.T) {
	s := newService(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := s.SignupFirst(context.Background(), "user"+string(rune('a'+i)), "password123"); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d signups succeeded", ok)
	}
}

func TestAuthenticate(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	s.SignupFirst(ctx, "Alex", "correct horse")
	if _, err := s.Authenticate(ctx, "alex", "correct horse"); err != nil {
		t.Fatalf("case-insensitive username failed: %v", err)
	}
	for _, c := range [][2]string{{"alex", "wrong password"}, {"nobody", "correct horse"}} {
		if _, err := s.Authenticate(ctx, c[0], c[1]); !errors.Is(err, ErrBadLogin) {
			t.Errorf("%v: err = %v", c, err)
		}
	}
}

func TestValidation(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	for _, c := range []struct {
		user, pass string
		want       error
	}{
		{"", "password123", ErrBadUsername},
		{"alex", "short", ErrShortPassword},
		{"alex", string(make([]byte, 73)), ErrLongPassword},
	} {
		if _, err := s.SignupFirst(ctx, c.user, c.pass); !errors.Is(err, c.want) {
			t.Errorf("%q/%d chars: err = %v, want %v", c.user, len(c.pass), err, c.want)
		}
	}
}

func TestResetPassword(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	before, _ := s.SignupFirst(ctx, "Alex", "correct horse")
	pw, err := s.ResetPassword(ctx, "alex")
	if err != nil {
		t.Fatal(err)
	}
	if len(pw) != 19 {
		t.Fatalf("password %q", pw)
	}
	if _, err := s.Authenticate(ctx, "alex", "correct horse"); !errors.Is(err, ErrBadLogin) {
		t.Fatal("old password still works")
	}
	after, err := s.Authenticate(ctx, "alex", pw)
	if err != nil {
		t.Fatal(err)
	}
	if after.Epoch != before.Epoch+1 {
		t.Fatalf("epoch %d -> %d", before.Epoch, after.Epoch)
	}
	if _, err := s.ResetPassword(ctx, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown user err = %v", err)
	}
	users, _ := s.List(ctx)
	if len(users) != 1 || users[0].Username != "Alex" {
		t.Fatalf("users = %+v", users)
	}
}
