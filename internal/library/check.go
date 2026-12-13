package library

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
)

type Level string

const (
	Error   Level = "error"
	Warning Level = "warning"
)

type Problem struct {
	Code    string `json:"code"`
	Level   Level  `json:"level"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
}

type Result struct {
	Path       string    `json:"path"`
	OK         bool      `json:"ok"`
	Problems   []Problem `json:"problems"`
	AudioFiles int       `json:"audio_files"`
	FreeBytes  uint64    `json:"free_bytes"`
}

type Env struct {
	InContainer bool
	MountInfo   string
}

const (
	lowSpace     = 5 << 30
	tooLittle    = 512 << 20
	audioSample  = 50
	walkLimit    = 20000
	checkPrefix  = ".jellybox-companion-check-"
	dockerSample = "/path/to/your/music"
)

func Check(path string, env Env) (r Result) {
	r = Result{Path: path, Problems: []Problem{}}
	defer func() {
		r.OK = true
		for _, p := range r.Problems {
			if p.Level == Error {
				r.OK = false
			}
		}
	}()

	if strings.TrimSpace(path) == "" {
		r.add(Error, "not_set", "The companion doesn't know where your music is.", env.setFix())
		return r
	}
	if !filepath.IsAbs(path) {
		r.add(Error, "not_absolute", fmt.Sprintf("%q is not a full path.", path), "Use the full path, for example /music or /srv/music.")
		return r
	}

	st, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		r.add(Error, "missing", fmt.Sprintf("%s doesn't exist%s.", path, env.where()), env.mountFix(path))
		return r
	case errors.Is(err, fs.ErrPermission):
		r.add(Error, "no_access", fmt.Sprintf("The companion isn't allowed to open %s.", path), env.ownerFix(path, ownerOf(path)))
		return r
	case err != nil:
		r.add(Error, "unreadable", fmt.Sprintf("%s can't be read: %v.", path, err), "")
		return r
	case !st.IsDir():
		r.add(Error, "not_a_folder", fmt.Sprintf("%s is a file, not a folder.", path), "Point the companion at the folder that holds your music.")
		return r
	}

	if env.InContainer && runtime.GOOS == "linux" {
		if mounted, err := isMounted(path, env.mountInfo()); err == nil && !mounted {
			r.add(Error, "not_mounted",
				fmt.Sprintf("%s is not connected to a folder on your computer. Albums copied there would disappear when the container is recreated.", path),
				env.mountFix(path))
		}
	}

	r.checkWritable(path, env)
	r.checkOwner(path, env)
	r.checkSpace(path)

	r.AudioFiles = countAudio(path, audioSample)
	if r.AudioFiles == 0 {
		r.add(Warning, "no_music", fmt.Sprintf("%s has no music in it. Is it the right folder?", path), "")
	}
	return r
}

func (r *Result) add(level Level, code, message, fix string) {
	r.Problems = append(r.Problems, Problem{Code: code, Level: level, Message: message, Fix: fix})
}

func (r *Result) checkWritable(path string, env Env) {
	name := filepath.Join(path, checkPrefix+randomHex(6))
	err := os.WriteFile(name, []byte("ok"), 0o644)
	if err == nil {
		renamed := name + ".moved"
		err = os.Rename(name, renamed)
		if err == nil {
			err = os.Remove(renamed)
		} else {
			os.Remove(name)
		}
	}
	switch {
	case err == nil:
	case errors.Is(err, syscall.EROFS):
		r.add(Error, "read_only", fmt.Sprintf("%s is read-only, so the companion can't add albums to it.", path), env.readOnlyFix())
	case errors.Is(err, fs.ErrPermission):
		r.add(Error, "no_permission", fmt.Sprintf("The companion isn't allowed to write to %s.", path), env.ownerFix(path, ownerOf(path)))
	default:
		r.add(Error, "not_writable", fmt.Sprintf("Writing a test file to %s failed: %v.", path, err), "")
	}
}

func (r *Result) checkOwner(path string, env Env) {
	o := ownerOf(path)
	if !o.known || o.self.uid != 0 || o.uid == 0 {
		return
	}
	r.add(Warning, "runs_as_root",
		"The companion runs as root, so new albums will belong to root while your music belongs to "+o.label()+".",
		env.ownerFix(path, o))
}

func (r *Result) checkSpace(path string) {
	free, ok := freeSpace(path)
	if !ok {
		return
	}
	r.FreeBytes = free
	switch {
	case free < tooLittle:
		r.add(Error, "disk_full", fmt.Sprintf("Only %s free where %s lives.", humanBytes(free), path), "Free up some space on that disk.")
	case free < lowSpace:
		r.add(Warning, "low_space", fmt.Sprintf("Only %s free where %s lives. A few albums will fill it.", humanBytes(free), path), "")
	}
}

func (e Env) where() string {
	if e.InContainer {
		return " inside the container"
	}
	return ""
}

func (e Env) setFix() string {
	if e.InContainer {
		return fmt.Sprintf("Add your music folder under volumes: of the jellybox-companion service, for example `- %s:/music`, then recreate the container.", dockerSample)
	}
	return "Pick your music folder below, or start the companion with --library /path/to/your/music."
}

func (e Env) mountFix(path string) string {
	if e.InContainer {
		return fmt.Sprintf("Add `- %s:%s` under volumes: of the jellybox-companion service, using the folder on your computer where the music is, then recreate the container (docker compose up -d).", dockerSample, path)
	}
	return "Check the path. If it's on a network share or an external disk, make sure it's connected."
}

func (e Env) readOnlyFix() string {
	if e.InContainer {
		return "Your music is mounted read-only. In the jellybox-companion service, remove `:ro` from the end of the music line under volumes:, then recreate the container."
	}
	return "The disk or share is mounted read-only. Mount it with write access."
}

func (e Env) ownerFix(path string, o owner) string {
	if !o.known {
		return "Give the companion's user write access to " + path + "."
	}
	if o.uid == 0 && e.InContainer {
		return fmt.Sprintf("The folder belongs to root. If it's empty, the path on the left of the music line under volumes: is probably wrong and Docker created it; fix the path and recreate the container. If it holds your music, run `sudo chown -R %d:%d <that folder>` on the host.", o.self.uid, o.self.gid)
	}
	if o.uid == 0 {
		return fmt.Sprintf("%s belongs to root. Run `sudo chown -R %d:%d %s`, or pick a folder your user owns.", path, o.self.uid, o.self.gid, path)
	}
	if e.InContainer {
		return fmt.Sprintf("Add `user: \"%d:%d\"` to the jellybox-companion service so it runs as the owner of your music, then recreate the container.", o.uid, o.gid)
	}
	return fmt.Sprintf("Run the companion as %s, the owner of %s.", o.label(), path)
}

func (e Env) mountInfo() string {
	if e.MountInfo != "" {
		return e.MountInfo
	}
	return "/proc/self/mountinfo"
}

func isMounted(path, mountInfo string) (bool, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false, err
	}
	f, err := os.Open(mountInfo)
	if err != nil {
		return false, err
	}
	defer f.Close()
	best := ""
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 5 {
			continue
		}
		mp := unescapeMount(fields[4])
		if (real == mp || strings.HasPrefix(real, strings.TrimRight(mp, "/")+"/")) && len(mp) > len(best) {
			best = mp
		}
	}
	if err := sc.Err(); err != nil {
		return false, err
	}
	return best != "" && best != "/", nil
}

func unescapeMount(s string) string {
	r := strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)
	return r.Replace(s)
}

func countAudio(root string, limit int) int {
	n, seen := 0, 0
	stop := errors.New("stop")
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		seen++
		if seen > walkLimit {
			return stop
		}
		if d.IsDir() {
			if p != root && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if audio.IsAudioFile(d.Name()) {
			n++
			if n >= limit {
				return stop
			}
		}
		return nil
	})
	return n
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func humanBytes(b uint64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := uint64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
