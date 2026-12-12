package intake

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/cue"
)

const encodingWarningPrefix = "The cue sheet was written in "

var ErrNoCueFile = errors.New("this album has no cue sheet file")

func encodingWarning(enc string) string {
	return encodingWarningPrefix + enc + ". Check that the titles look right, or pick another text encoding."
}

func Reparse(a *Album, root, encoding string) error {
	if a.Cue == "" {
		return ErrNoCueFile
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(a.Cue)))
	if err != nil {
		return err
	}
	sheet, err := cue.ParseWith(raw, encoding)
	if err != nil {
		return err
	}
	if len(a.Sheet.Tracks()) != len(sheet.Tracks()) {
		return fmt.Errorf("the cue sheet reads differently in %s", sheet.Encoding)
	}
	a.Sheet = sheet
	p := &a.Preview
	p.Artist = firstNonEmpty(sheet.Performer, p.Artist)
	p.Title = firstNonEmpty(sheet.Title, p.Title)
	p.Genre = firstNonEmpty(sheet.Genre(), p.Genre)
	byNumber := map[int]cue.Track{}
	for _, t := range sheet.Tracks() {
		byNumber[t.Number] = t
	}
	disc := 0
	if len(a.Sources) > 0 {
		disc = a.Sources[0].Disc
	}
	for i := range p.Tracks {
		t := &p.Tracks[i]
		ct, ok := byNumber[t.Number]
		if !ok || t.Disc != disc {
			continue
		}
		t.Title = ct.Title
		t.Artist = firstNonEmpty(ct.Performer, sheet.Performer)
		t.Composer = ct.Songwriter
	}
	a.Warnings = slices.DeleteFunc(a.Warnings, func(w string) bool { return strings.HasPrefix(w, encodingWarningPrefix) })
	return nil
}
