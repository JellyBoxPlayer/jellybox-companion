package library

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func codes(r Result) []string {
	var out []string
	for _, p := range r.Problems {
		out = append(out, p.Code)
	}
	return out
}

func has(r Result, code string) bool {
	for _, p := range r.Problems {
		if p.Code == code {
			return true
		}
	}
	return false
}

func TestGoodFolder(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "Artist", "Album"), 0o755)
	os.WriteFile(filepath.Join(dir, "Artist", "Album", "01.flac"), []byte("x"), 0o644)
	r := Check(dir, Env{})
	if !r.OK || r.AudioFiles != 1 {
		t.Fatalf("result = %+v", r)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), checkPrefix) {
			t.Fatalf("check file left behind: %s", e.Name())
		}
	}
}

func TestEmptyFolderIsOnlyAWarning(t *testing.T) {
	r := Check(t.TempDir(), Env{})
	if !r.OK || !has(r, "no_music") {
		t.Fatalf("result = %+v", r)
	}
}

func TestHiddenFoldersAreNotCounted(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".jellybox-import", "job"), 0o755)
	os.WriteFile(filepath.Join(dir, ".jellybox-import", "job", "01.flac"), []byte("x"), 0o644)
	if r := Check(dir, Env{}); r.AudioFiles != 0 {
		t.Fatalf("audio files = %d", r.AudioFiles)
	}
}

func TestMissingNotSetRelativeAndFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	os.WriteFile(file, nil, 0o644)
	for path, code := range map[string]string{
		"":                           "not_set",
		"music":                      "not_absolute",
		filepath.Join(dir, "absent"): "missing",
		file:                         "not_a_folder",
	} {
		r := Check(path, Env{})
		if r.OK || !has(r, code) {
			t.Errorf("Check(%q) = %v, want %s", path, codes(r), code)
		}
	}
}

func TestDockerFixMentionsVolumes(t *testing.T) {
	r := Check(filepath.Join(t.TempDir(), "music"), Env{InContainer: true})
	if len(r.Problems) == 0 || !strings.Contains(r.Problems[0].Fix, "volumes:") {
		t.Fatalf("problems = %+v", r.Problems)
	}
}

func TestNoPermission(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("permissions don't apply")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)
	r := Check(dir, Env{})
	if r.OK || !has(r, "no_permission") {
		t.Fatalf("problems = %v", codes(r))
	}
}

func TestNotMountedInContainer(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("mountinfo is Linux only")
	}
	dir := t.TempDir()
	music := filepath.Join(dir, "music")
	other := filepath.Join(dir, "mounted")
	os.MkdirAll(music, 0o755)
	os.MkdirAll(other, 0o755)
	info := filepath.Join(dir, "mountinfo")
	os.WriteFile(info, []byte(
		"1 0 0:1 / / rw - overlay overlay rw\n"+
			"2 1 0:2 / "+strings.ReplaceAll(other, " ", `\040`)+" rw - ext4 /dev/sda1 rw\n"), 0o644)

	r := Check(music, Env{InContainer: true, MountInfo: info})
	if r.OK || !has(r, "not_mounted") {
		t.Fatalf("music problems = %v", codes(r))
	}
	r = Check(other, Env{InContainer: true, MountInfo: info})
	if has(r, "not_mounted") {
		t.Fatalf("mounted folder flagged: %v", codes(r))
	}
	r = Check(music, Env{MountInfo: info})
	if has(r, "not_mounted") {
		t.Fatal("mount check should only run in a container")
	}
}

func TestHumanBytes(t *testing.T) {
	if got := humanBytes(5 << 30); got != "5.0 GB" {
		t.Fatalf("got %s", got)
	}
}

func TestRootOwnedFolderNeverSuggestsRunningAsRoot(t *testing.T) {
	root := owner{known: true, uid: 0, gid: 0, self: ids{uid: 1000, gid: 1000}}
	for _, env := range []Env{{}, {InContainer: true}} {
		fix := env.ownerFix("/music", root)
		if strings.Contains(fix, `user: "0:0"`) || !strings.Contains(fix, "chown -R 1000:1000") {
			t.Errorf("fix (container %v) = %q", env.InContainer, fix)
		}
	}
	other := owner{known: true, uid: 1001, gid: 100, self: ids{uid: 1000, gid: 1000}}
	if fix := (Env{InContainer: true}).ownerFix("/music", other); !strings.Contains(fix, `user: "1001:100"`) {
		t.Errorf("fix for another owner = %q", fix)
	}
}
