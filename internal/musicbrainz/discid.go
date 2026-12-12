package musicbrainz

import (
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

const (
	samplesPerSector = 588
	leadIn           = 150
)

type TOC struct {
	First   int
	Last    int
	LeadOut int
	Offsets []int
}

var discIDEncoding = base64.NewEncoding("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._").WithPadding('-')

func (t TOC) ID() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%02X%02X%08X", t.First, t.Last, t.LeadOut)
	for i := 0; i < 99; i++ {
		v := 0
		if i < len(t.Offsets) {
			v = t.Offsets[i]
		}
		fmt.Fprintf(&b, "%08X", v)
	}
	sum := sha1.Sum([]byte(b.String()))
	return discIDEncoding.EncodeToString(sum[:])
}

func (t TOC) String() string {
	parts := []string{strconv.Itoa(t.First), strconv.Itoa(t.Last), strconv.Itoa(t.LeadOut)}
	for _, o := range t.Offsets {
		parts = append(parts, strconv.Itoa(o))
	}
	return strings.Join(parts, " ")
}

func SectorsFromSamples(samples int64) int {
	return int(samples / samplesPerSector)
}

func NewTOC(first int, starts []int, totalSectors int) TOC {
	t := TOC{First: first, Last: first + len(starts) - 1, LeadOut: totalSectors + leadIn}
	for _, s := range starts {
		t.Offsets = append(t.Offsets, s+leadIn)
	}
	return t
}
