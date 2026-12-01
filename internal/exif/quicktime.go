package exif

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"time"
)

/*
The mvhd atom contains metadata and information about the entire movie or presentation, such as its duration,
time scale, preferred playback rate, and more.

Here are some of the main attributes found in the mvhd atom:

- Timescale: This value indicates the time scale for the media presentation,
   which represents the number of time units per second. It allows for accurate timing of media content in the file.

- Duration: The duration is the total time the movie or presentation lasts,
	expressed in the time scale units defined in the file.

-  Preferred Rate: The preferred rate is the intended playback rate for the movie.
	It can be used to set the default playback speed when the media is played.

- Preferred Volume: The preferred volume specifies the default audio volume for the media playback.

- Matrix Structure: The mvhd atom may contain a matrix structure
		that defines transformations to be applied when rendering the video content, such as scaling or rotation.

-  Creation and Modification Time: The mvhd atom also stores the creation time and modification time
	of the movie or presentation.

In total, the minimum size of the mvhd atom is 108 bytes (version 0) or 120 bytes (version 1).
If any of the optional fields are present, the size of the atom would increase accordingly.
*/

type MvhdAtom struct {
	Marker           []byte // 4 bytes
	Version          uint8
	Flags            []byte // 3 bytes
	CreationTime     time.Time
	ModificationTime time.Time
	// ignored fields:
	// Timescale        uint32
	// Duration         uint32
	// Rate             float32
	// Volume           float32
	// Matrix           [9]int32
	// NextTrackID      uint32
}

// findMovieBox walks direct children only. A matching box's payload is
// bounded by its declared size and by the enclosing reader.
func findMovieBox(r io.Reader, kind string) (io.Reader, error) {
	var header [8]byte
	for {
		if _, err := io.ReadFull(r, header[:]); err != nil {
			return nil, fmt.Errorf("finding %s: %w", kind, err)
		}
		matches := string(header[4:]) == kind
		size := uint64(binary.BigEndian.Uint32(header[:4]))
		headerSize := uint64(len(header))
		switch size {
		case 0: // This box occupies the rest of the container.
			if matches {
				return r, nil
			}
			return nil, fmt.Errorf("%s: %w", kind, io.EOF)
		case 1:
			if _, err := io.ReadFull(r, header[:]); err != nil {
				return nil, err
			}
			size = binary.BigEndian.Uint64(header[:])
			headerSize += 8
		}
		if size < headerSize || size > math.MaxInt64 {
			return nil, fmt.Errorf("invalid movie box size %d", size)
		}
		payload := int64(size - headerSize)
		if parent, ok := r.(*io.LimitedReader); ok && payload > parent.N {
			return nil, io.ErrUnexpectedEOF
		}
		if matches {
			return io.LimitReader(r, payload), nil
		}
		// Skip large mdat payloads without reading them when the source is a file.
		if seeker, ok := r.(io.Seeker); ok {
			if _, err := seeker.Seek(payload, io.SeekCurrent); err != nil {
				return nil, err
			}
		} else if _, err := io.CopyN(io.Discard, r, payload); err != nil {
			return nil, err
		}
	}
}

func decodeMvhdAtom(r io.Reader) (*MvhdAtom, error) {
	var fullBox [4]byte
	if _, err := io.ReadFull(r, fullBox[:]); err != nil {
		return nil, err
	}
	var created, modified uint64
	switch fullBox[0] {
	case 0:
		var fields [8]byte
		if _, err := io.ReadFull(r, fields[:]); err != nil {
			return nil, err
		}
		created = uint64(binary.BigEndian.Uint32(fields[:4]))
		modified = uint64(binary.BigEndian.Uint32(fields[4:]))
	case 1:
		var fields [16]byte
		if _, err := io.ReadFull(r, fields[:]); err != nil {
			return nil, err
		}
		created = binary.BigEndian.Uint64(fields[:8])
		modified = binary.BigEndian.Uint64(fields[8:])
	default:
		return nil, fmt.Errorf("unsupported mvhd version %d", fullBox[0])
	}
	// QuickTime timestamps count whole seconds starting January 1, 1904.
	const epochOffset = 2082844800
	return &MvhdAtom{
		Marker: []byte("mvhd"), Version: fullBox[0], Flags: fullBox[1:],
		CreationTime:     time.Unix(int64(created)-epochOffset, 0),
		ModificationTime: time.Unix(int64(modified)-epochOffset, 0),
	}, nil
}
