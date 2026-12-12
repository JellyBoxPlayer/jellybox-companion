package store

import (
	"context"
	"encoding/json"
	"testing"
)

func TestSettingsAndJobsSurviveReopen(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, "libraries", []string{"/music"}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutJob(ctx, JobRow{ID: "j1", Owner: "u1", State: "analysing", Data: json.RawMessage(`{"a":1}`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutJob(ctx, JobRow{ID: "j1", Owner: "u1", State: "needs_review", Data: json.RawMessage(`{"a":2}`)}); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var libs []string
	if err := s.Setting(ctx, "libraries", &libs); err != nil || len(libs) != 1 || libs[0] != "/music" {
		t.Fatalf("libraries = %v, %v", libs, err)
	}
	if err := s.Setting(ctx, "missing", &libs); err != ErrNotFound {
		t.Fatalf("missing setting err = %v", err)
	}
	j, err := s.Job(ctx, "j1")
	if err != nil {
		t.Fatal(err)
	}
	if j.State != "needs_review" || string(j.Data) != `{"a":2}` {
		t.Fatalf("job = %+v", j)
	}
	jobs, err := s.Jobs(ctx, "other")
	if err != nil || len(jobs) != 0 {
		t.Fatalf("jobs for other owner = %v, %v", jobs, err)
	}
	all, err := s.Jobs(ctx, "")
	if err != nil || len(all) != 1 {
		t.Fatalf("all jobs = %v, %v", all, err)
	}
}
