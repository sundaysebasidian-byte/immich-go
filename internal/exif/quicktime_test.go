package exif

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
	"time"
)

// movieBox builds a regular, extended-size or end-of-container movie box.
func movieBox(kind string, sizeMode int, payload []byte) []byte {
	n := 8 + len(payload)
	var b []byte
	if sizeMode == 1 {
		b = binary.BigEndian.AppendUint32(b, 1)
		b = append(b, kind...)
		b = binary.BigEndian.AppendUint64(b, uint64(n+8))
	} else {
		if sizeMode == 0 {
			n = 0
		}
		b = binary.BigEndian.AppendUint32(b, uint32(n))
		b = append(b, kind...)
	}
	return append(b, payload...)
}

func movieDates(version byte, created, modified time.Time) []byte {
	data := []byte{version, 0, 0, 0}
	for _, stamp := range []time.Time{created, modified} {
		s := uint64(stamp.Unix() + 2082844800)
		if version == 1 {
			data = binary.BigEndian.AppendUint64(data, s)
		} else {
			data = binary.BigEndian.AppendUint32(data, uint32(s))
		}
	}
	// Include the rest of the fixed movie header, including the wider v1 duration.
	padding := 88
	if version == 1 {
		padding += 4
	}
	return movieBox("mvhd", -1, append(data, make([]byte, padding)...))
}

func TestMovieHeaderDate(t *testing.T) {
	captured := time.Date(2026, 11, 23, 4, 31, 47, 0, time.UTC)
	modified := captured.Add(24 * time.Hour)
	decoy := movieDates(0, captured.AddDate(-20, 0, 0), captured.AddDate(-20, 0, 0))
	future := time.Date(2050, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		data []byte
		want time.Time
	}{
		{"media data before movie", append(movieBox("mdat", -1, decoy), movieBox("moov", -1, movieDates(0, captured, modified))...), captured},
		{"unrelated movie child", movieBox("moov", 0, append(movieBox("free", -1, decoy), movieDates(0, captured, modified)...)), captured},
		{"extended sizes and 64-bit time", movieBox("moov", 1, movieBox("mvhd", 1, movieDates(1, future, modified)[8:])), future},
		{"end-of-container header", movieBox("moov", -1, movieBox("mvhd", 0, movieDates(0, captured, modified)[8:])), captured},
	} {
		for _, input := range []struct {
			kind   string
			reader io.Reader
		}{
			{"seekable", bytes.NewReader(tc.data)},
			{"stream", struct{ io.Reader }{bytes.NewReader(tc.data)}},
		} {
			t.Run(tc.name+"/"+input.kind, func(t *testing.T) {
				md, err := readMP4Metadata(input.reader)
				if err != nil {
					t.Fatal(err)
				}
				if !md.DateTaken.Equal(tc.want) {
					t.Fatalf("got %s, want %s", md.DateTaken, tc.want)
				}
			})
		}
	}
}

func TestMovieDateNeedsMovieHeader(t *testing.T) {
	stamp := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"only media data", movieBox("mdat", 0, movieDates(0, stamp, stamp))},
		{"short header", movieBox("moov", -1, movieBox("mvhd", -1, []byte{0, 0, 0, 0}))},
		{"unsupported header version", movieBox("moov", -1, movieBox("mvhd", -1, append([]byte{2}, make([]byte, 100)...)))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := readMP4Metadata(bytes.NewReader(tc.data)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
