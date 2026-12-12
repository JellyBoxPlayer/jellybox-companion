package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/accounts"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

func TestResetPasswordCommand(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	if err := resetPassword(config.Config{DataDir: dir}, &out); err == nil || !strings.Contains(err.Error(), "no companion data") {
		t.Fatalf("empty dir err = %v", err)
	}

	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	acc := accounts.New(st)
	if _, err := acc.SignupFirst(context.Background(), "owner", "old password"); err != nil {
		t.Fatal(err)
	}
	st.Close()

	out.Reset()
	if err := resetPassword(config.Config{DataDir: dir}, &out); err != nil || !strings.Contains(out.String(), "  owner\n") {
		t.Fatalf("list = %q, %v", out.String(), err)
	}
	if err := resetPassword(config.Config{DataDir: dir, Args: []string{"ghost"}}, &out); err == nil {
		t.Fatal("unknown user should fail")
	}

	out.Reset()
	if err := resetPassword(config.Config{DataDir: dir, Args: []string{"owner"}}, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out.String(), "\n")
	password := strings.TrimSpace(lines[2])

	st, _ = store.Open(dir)
	defer st.Close()
	if _, err := accounts.New(st).Authenticate(context.Background(), "owner", password); err != nil {
		t.Fatalf("printed password %q doesn't work: %v", password, err)
	}
}
