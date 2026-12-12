package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/accounts"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/config"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/store"
)

func resetPassword(cfg config.Config, out io.Writer) error {
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "companion.db")); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no companion data in %s; pass --data-dir or set DATA_DIR to the folder the companion uses", cfg.DataDir)
	}
	st, err := store.Open(cfg.DataDir)
	if err != nil {
		return err
	}
	defer st.Close()
	acc := accounts.New(st)
	ctx := context.Background()

	if len(cfg.Args) == 0 {
		users, err := acc.List(ctx)
		if err != nil {
			return err
		}
		if len(users) == 0 {
			fmt.Fprintln(out, "There are no accounts yet. Open the companion's page to create one.")
			return nil
		}
		fmt.Fprintln(out, "Accounts:")
		for _, u := range users {
			fmt.Fprintf(out, "  %s\n", u.Username)
		}
		fmt.Fprintln(out, "\nRun again with a username to give it a new password:")
		fmt.Fprintln(out, "  jellybox-companion reset-password <username>")
		return nil
	}

	username := cfg.Args[0]
	password, err := acc.ResetPassword(ctx, username)
	if errors.Is(err, accounts.ErrNotFound) {
		return fmt.Errorf("there is no account called %q; run reset-password without a name to list them", username)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "New password for %s:\n\n  %s\n\nSign in with it on the companion's page. Everyone signed in as %s has been signed out.\n", username, password, username)
	return nil
}
