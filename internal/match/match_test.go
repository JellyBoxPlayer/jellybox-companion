package match

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uploadedlobster.com/mbtypes"
	mb "go.uploadedlobster.com/musicbrainzws2"

	"github.com/JellyBoxPlayer/jellybox-companion/internal/audio"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/cue"
	"github.com/JellyBoxPlayer/jellybox-companion/internal/intake"
)

type fakeSource struct {
	releases map[string]mb.Release
	disc     *mb.DiscID
	search   []mb.Release
	queries  []string
}

func (f *fakeSource) Release(_ context.Context, id string) (mb.Release, error) {
	if r, ok := f.releases[id]; ok {
		return r, nil
	}
	return mb.Release{}, &mb.ClientError{StatusCode: 404, Message: "not found"}
}

func (f *fakeSource) DiscID(_ context.Context, id, toc string) (mb.DiscID, error) {
	f.queries = append(f.queries, "discid:"+id)
	if f.disc == nil {
		return mb.DiscID{}, &mb.ClientError{StatusCode: 404, Message: "not found"}
	}
	return *f.disc, nil
}

func (f *fakeSource) SearchReleases(_ context.Context, q string, _ int) ([]mb.Release, error) {
	f.queries = append(f.queries, q)
	return f.search, nil
}

func secs(s float64) mbtypes.Duration {
	return mbtypes.Duration{Duration: time.Duration(s * float64(time.Second))}
}

func release(id string, lengths ...float64) mb.Release {
	m := mb.Medium{Position: 1, Format: "CD"}
	for i, l := range lengths {
		m.Tracks = append(m.Tracks, mb.Track{
			ID: mbtypes.MBID("t" + string(rune('a'+i))), Title: "Real " + string(rune('A'+i)), Position: i + 1, Length: secs(l),
			Recording: mb.Recording{ID: mbtypes.MBID("r" + string(rune('a'+i)))},
		})
	}
	return mb.Release{
		ID: mbtypes.MBID(id), Title: "Real Album", Score: 100, Status: "Official",
		ArtistCredit: mb.ArtistCredit{{Name: "Real Band", Artist: mb.Artist{ID: "artist-1"}}},
		Date:         mbtypes.PartialDate{Year: 1994, Month: 3},
		ReleaseGroup: &mb.ReleaseGroup{ID: "rg-1", PrimaryType: "Album", FirstReleaseDate: mbtypes.PartialDate{Year: 1993}},
		Genres:       []mb.Genre{{Tag: mb.Tag{Name: "alternative rock", Count: 5}}, {Tag: mb.Tag{Name: "rock", Count: 2}}},
		Media:        mb.MediaList{m},
		Barcode:      "0123456789012",
	}
}

func cueAlbum() intake.Album {
	sheet := &cue.Sheet{Performer: "band", Title: "album"}
	tracks := []intake.PreviewTrack{
		{Number: 1, Title: "one", Duration: 100, Source: "img.flac", Cut: true, Start: 0},
		{Number: 2, Title: "two", Duration: 200, Source: "img.flac", Cut: true, Start: 7500},
		{Number: 3, Title: "three", Duration: 50, Source: "img.flac", Cut: true, Start: 22500},
	}
	return intake.Album{
		Kind: intake.KindCueImage, Sheet: sheet,
		Sources: []intake.Source{{Path: "img.flac", Info: audio.Info{Codec: "flac", Lossless: true, SampleRate: 44100, Channels: 2, Duration: 350, Samples: 350 * 44100}}},
		Preview: intake.Preview{Artist: "band", Title: "album", Tracks: tracks},
	}
}

func TestTOCFromCue(t *testing.T) {
	toc, ok := TOCFor(cueAlbum())
	if !ok {
		t.Fatal("no toc")
	}
	if toc.String() != "1 3 26400 150 7650 22650" {
		t.Fatalf("toc = %s", toc)
	}
	a := cueAlbum()
	a.Sources[0].Info.SampleRate = 96000
	if _, ok := TOCFor(a); ok {
		t.Fatal("a 96 kHz file is not a CD image")
	}
}

func TestDiscIDMatchIsExactAndApplied(t *testing.T) {
	r := release("rel-1", 101, 199, 50)
	toc, _ := TOCFor(cueAlbum())
	r.Media[0].Discs = []mb.DiscID{{ID: toc.ID()}}
	src := &fakeSource{disc: &mb.DiscID{ID: toc.ID(), Releases: []mb.Release{r}}}
	res := Matcher{Source: src}.Match(context.Background(), cueAlbum())
	if res.Status != StatusExact || res.Method != "discid" {
		t.Fatalf("res = %+v", res)
	}
	p := res.Preview
	if p.Title != "Real Album" || p.Artist != "Real Band" || p.Year != "1994" || p.Date != "1994-03" || p.OriginalDate != "1993" ||
		p.Genre != "Alternative Rock" || p.MBAlbumID != "rel-1" || p.MBReleaseGroupID != "rg-1" || p.ReleaseType != "album" {
		t.Fatalf("preview = %+v", p)
	}
	if p.Tracks[1].Title != "Real B" || p.Tracks[1].MBRecordingID != "rb" || p.Tracks[1].Start != 7500 || p.Tracks[1].Source != "img.flac" {
		t.Fatalf("track = %+v", p.Tracks[1])
	}
}

func TestSearchRejectsWrongLengths(t *testing.T) {
	a := cueAlbum()
	a.Sheet = nil
	good, bad := release("good", 100, 201, 52), release("bad", 300, 10, 40)
	src := &fakeSource{releases: map[string]mb.Release{"good": good, "bad": bad}, search: []mb.Release{bad, good}}
	res := Matcher{Source: src}.Match(context.Background(), a)
	if res.Status != StatusCheck || res.Release.ID != "good" {
		t.Fatalf("res = %+v", res)
	}
	src.search = []mb.Release{bad}
	if res := (Matcher{Source: src}).Match(context.Background(), a); res.Status != StatusNone {
		t.Fatalf("only bad candidates gave %+v", res)
	}
}

func TestBarcodeComesBeforeSearch(t *testing.T) {
	a := cueAlbum()
	a.Sheet = nil
	a.Preview.Barcode = "0123456789012"
	r := release("rel-b", 100, 200, 50)
	src := &fakeSource{releases: map[string]mb.Release{"rel-b": r}, search: []mb.Release{r}}
	res := Matcher{Source: src}.Match(context.Background(), a)
	if res.Method != "barcode" || res.Status != StatusExact || src.queries[0] != "barcode:0123456789012" {
		t.Fatalf("res = %+v queries = %v", res, src.queries)
	}
}

func TestManualAcceptsLinks(t *testing.T) {
	r := release("8f5e2c47-31a5-4e3b-9b67-0e4f1d7d0a11", 100, 200, 50)
	src := &fakeSource{releases: map[string]mb.Release{string(r.ID): r}}
	res, err := Matcher{Source: src}.Manual(context.Background(), cueAlbum(), "https://musicbrainz.org/release/8F5E2C47-31a5-4e3b-9b67-0e4f1d7d0a11/discids")
	if err != nil || res.Release.Title != "Real Album" {
		t.Fatalf("res = %+v err = %v", res, err)
	}
	if _, err := (Matcher{Source: src}).Manual(context.Background(), cueAlbum(), "nonsense"); !errors.Is(err, ErrNotARelease) {
		t.Fatalf("err = %v", err)
	}
	short := release("8f5e2c47-31a5-4e3b-9b67-0e4f1d7d0a12", 100, 200)
	src.releases[string(short.ID)] = short
	if _, err := (Matcher{Source: src}).Manual(context.Background(), cueAlbum(), string(short.ID)); !errors.Is(err, ErrShape) {
		t.Fatalf("err = %v", err)
	}
}

func TestOfflineIsReported(t *testing.T) {
	a := cueAlbum()
	src := &erroringSource{}
	res := Matcher{Source: src}.Match(context.Background(), a)
	if res.Status != StatusError {
		t.Fatalf("res = %+v", res)
	}
}

type erroringSource struct{}

func (erroringSource) Release(context.Context, string) (mb.Release, error) {
	return mb.Release{}, errors.New("offline")
}
func (erroringSource) DiscID(context.Context, string, string) (mb.DiscID, error) {
	return mb.DiscID{}, errors.New("offline")
}
func (erroringSource) SearchReleases(context.Context, string, int) ([]mb.Release, error) {
	return nil, errors.New("offline")
}
