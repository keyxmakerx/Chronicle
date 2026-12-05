package media

import (
	"errors"
	"math"
	"time"
)

// A token loop is a short silent clip, so the limits are tight: they bound
// what a Player can store and what every table member's browser decodes.
const (
	// MaxTokenLoopBytes is the largest token loop accepted, whatever the
	// site-wide upload limit is.
	MaxTokenLoopBytes = 2 * 1024 * 1024

	// MaxTokenLoopDuration is the longest clip accepted.
	MaxTokenLoopDuration = 4 * time.Second
)

// Matroska element ids read only for the token loop check, in conventional
// form with the length-marker bits kept (see readEBMLID).
const (
	ebmlInfoID          = 0x1549A966 // Segment\Info
	ebmlTimecodeScaleID = 0x2AD7B1   // Info\TimecodeScale (ns per tick)
	ebmlDurationID      = 0x4489     // Info\Duration (float, in ticks)
	ebmlClusterID       = 0x1F43B675 // Segment\Cluster
	ebmlClusterTimeID   = 0xE7       // Cluster\Timecode
	ebmlSimpleBlockID   = 0xA3       // Cluster\SimpleBlock
	ebmlBlockGroupID    = 0xA0       // Cluster\BlockGroup
	ebmlBlockID         = 0xA1       // BlockGroup\Block

	ebmlTrackTypeAudio = 2

	// defaultTimecodeScale is Matroska's default when Info omits it: one
	// millisecond per tick.
	defaultTimecodeScale = 1_000_000
)

// tokenLoopMaxElements bounds how many element headers the loop check reads.
// Every element is skipped by its declared size, so this keeps worst-case work
// constant: a 2 MiB file of two-byte elements fits well inside it.
const tokenLoopMaxElements = 1 << 20

// Reasons a token loop is refused; they are shown to the uploader.
var (
	errLoopNotWebM    = errors.New("the moving token must be a WebM video")
	errLoopNoVideo    = errors.New("the moving token has no video track")
	errLoopHasAudio   = errors.New("the moving token must be silent: it has an audio track")
	errLoopNoDuration = errors.New("the length of the moving token could not be read")
	errLoopTooLong    = errors.New("the moving token is longer than 4 seconds")
	errLoopTooBig     = errors.New("the moving token is larger than 2 MB")
	errLoopMalformed  = errors.New("the moving token file is damaged or not a plain WebM")
)

// loopInfo is what the structural read of a WebM learned.
type loopInfo struct {
	docType     string
	videoTracks int
	audioTracks int
	otherTracks int
	// declared is Info\Duration scaled to time, valid when haveDeclared.
	declared     time.Duration
	haveDeclared bool
	// observed is the latest block time seen across the clusters, valid when
	// haveObserved. Chrome's MediaRecorder writes no Duration, so this is how
	// its files are measured.
	observed     time.Duration
	haveObserved bool
}

// validateTokenLoop decides whether data is a token loop: at most 2 MiB, a
// WebM (EBML DocType exactly "webm"), at least one video track and no audio
// track, and no longer than 4 seconds. Only the bytes are consulted, never a
// name or a declared type.
//
// The length is the larger of the declared Duration and the latest block time:
// a file that understates its Duration in Info cannot slip a longer clip past
// the cap, and a file that omits Duration (a live recording) is still measured.
func validateTokenLoop(data []byte) error {
	if len(data) > MaxTokenLoopBytes {
		return errLoopTooBig
	}
	if len(data) < 4 || data[0] != 0x1A || data[1] != 0x45 || data[2] != 0xDF || data[3] != 0xA3 {
		return errLoopNotWebM
	}
	info, err := readLoopInfo(data)
	if err != nil {
		return err
	}
	if info.docType != "webm" {
		return errLoopNotWebM
	}
	if info.audioTracks > 0 {
		return errLoopHasAudio
	}
	if info.videoTracks == 0 {
		return errLoopNoVideo
	}
	length, ok := info.length()
	if !ok {
		return errLoopNoDuration
	}
	if length > MaxTokenLoopDuration {
		return errLoopTooLong
	}
	return nil
}

// length is the clip's duration and whether any could be read.
func (i loopInfo) length() (time.Duration, bool) {
	switch {
	case i.haveDeclared && i.haveObserved:
		if i.observed > i.declared {
			return i.observed, true
		}
		return i.declared, true
	case i.haveDeclared:
		return i.declared, true
	case i.haveObserved:
		return i.observed, true
	}
	return 0, false
}

// readLoopInfo walks the file once, flat, from the first byte.
//
// Segment, Cluster and BlockGroup are "entered": their children are read as
// the next elements in the stream rather than skipped by size. That one rule
// covers both a sized file and Chrome's MediaRecorder output, where Segment
// and Cluster have the unknown-size encoding and so have no end to jump to
// (a Cluster ends where the next Cluster begins). Every other element is
// skipped by its declared size, and an unknown size on one of those is
// refused because the next element could not be located.
func readLoopInfo(data []byte) (loopInfo, error) {
	var info loopInfo
	budget := tokenLoopMaxElements
	scale := int64(defaultTimecodeScale)
	var clusterTime int64
	sawSegment := false
	pos := 0

	for pos < len(data) {
		if budget <= 0 {
			return info, errLoopMalformed
		}
		budget--
		el, ok := readEBMLElement(data, pos)
		if !ok {
			// Trailing bytes after real content are tolerated; a file whose
			// very first element is unreadable is not a WebM.
			if pos == 0 {
				return info, errLoopNotWebM
			}
			break
		}
		switch el.id {
		case ebmlSegmentID:
			if sawSegment {
				return info, errLoopMalformed
			}
			sawSegment = true
			pos = el.contentPos
			continue
		case ebmlClusterID:
			clusterTime = 0
			pos = el.contentPos
			continue
		case ebmlBlockGroupID:
			pos = el.contentPos
			continue
		}

		if el.unknownSize {
			return info, errLoopMalformed
		}
		end := el.contentPos + int(min(el.contentSize, uint64(len(data))))
		if el.contentSize > uint64(len(data)-el.contentPos) {
			// Truncated element: what was read so far is all there is.
			end = len(data)
		}

		switch el.id {
		case ebmlHeaderID:
			readLoopHeader(data, el, end, &budget, &info)
		case ebmlInfoID:
			if d, ok := readLoopInfoElement(data, el, end, &budget, &scale); ok {
				info.declared, info.haveDeclared = d, true
			}
		case ebmlTracksID:
			if !readLoopTracks(data, el, end, &budget, &info) {
				return info, errLoopMalformed
			}
		case ebmlClusterTimeID:
			if v, ok := ebmlReadUint(data, el, end); ok && v <= math.MaxInt64 {
				clusterTime = int64(v)
			}
		case ebmlSimpleBlockID, ebmlBlockID:
			if rel, ok := blockRelativeTime(data[el.contentPos:end]); ok {
				if t, ok := ticksToDuration(clusterTime+rel, scale); ok && (!info.haveObserved || t > info.observed) {
					info.observed, info.haveObserved = t, true
				}
			}
		}
		pos = end
	}
	if !sawSegment {
		return info, errLoopNotWebM
	}
	return info, nil
}

// readLoopHeader reads the EBML header's DocType.
func readLoopHeader(data []byte, hdr ebmlElement, end int, budget *int, info *loopInfo) {
	ebmlWalkChildren(data, hdr.contentPos, end, budget, func(child ebmlElement) bool {
		if child.id == ebmlDocTypeID {
			info.docType = ebmlReadASCII(data, child, end)
		}
		return true
	})
}

// readLoopInfoElement reads Info's TimecodeScale into scale and returns the
// scaled Duration when Info carries one. Info may list the scale after the
// duration, so the duration is scaled only once both are read.
func readLoopInfoElement(data []byte, el ebmlElement, end int, budget *int, scale *int64) (time.Duration, bool) {
	var ticks float64
	haveTicks := false
	ebmlWalkChildren(data, el.contentPos, end, budget, func(child ebmlElement) bool {
		switch child.id {
		case ebmlTimecodeScaleID:
			if v, ok := ebmlReadUint(data, child, end); ok && v > 0 && v <= math.MaxInt32 {
				*scale = int64(v)
			}
		case ebmlDurationID:
			if f, ok := ebmlReadFloat(data, child, end); ok {
				ticks, haveTicks = f, true
			}
		}
		return true
	})
	if !haveTicks || ticks < 0 || math.IsNaN(ticks) || math.IsInf(ticks, 0) {
		return 0, false
	}
	// Clamp before converting so an absurd value is "too long", not an
	// overflow that wraps to a small number.
	ns := ticks * float64(*scale)
	if ns > float64(time.Hour) {
		return time.Hour, true
	}
	return time.Duration(ns), true
}

// readLoopTracks counts each kind of track. It reports false when a track's
// type cannot be read or the walk ran out of budget, since an unread track
// could be the audio one.
func readLoopTracks(data []byte, tracks ebmlElement, end int, budget *int, info *loopInfo) bool {
	clean := true
	exhausted := ebmlWalkChildren(data, tracks.contentPos, end, budget, func(entry ebmlElement) bool {
		if entry.id != ebmlTrackEntryID {
			return true
		}
		entryEnd := ebmlChildEnd(entry, end)
		typeKnown := false
		fieldsExhausted := ebmlWalkChildren(data, entry.contentPos, entryEnd, budget, func(field ebmlElement) bool {
			if field.id != ebmlTrackTypeID {
				return true
			}
			if v, ok := ebmlReadUint(data, field, entryEnd); ok {
				typeKnown = true
				switch v {
				case ebmlTrackTypeVideo:
					info.videoTracks++
				case ebmlTrackTypeAudio:
					info.audioTracks++
				default:
					info.otherTracks++
				}
			}
			return true
		})
		if fieldsExhausted || !typeKnown {
			clean = false
		}
		return true
	})
	return clean && !exhausted
}

// ebmlReadFloat returns el's content as a 4 or 8 byte big-endian float.
func ebmlReadFloat(data []byte, el ebmlElement, parentEnd int) (float64, bool) {
	end := ebmlChildEnd(el, parentEnd)
	if end > len(data) || end <= el.contentPos {
		return 0, false
	}
	switch end - el.contentPos {
	case 4:
		v, _ := ebmlReadUint(data, el, parentEnd)
		return float64(math.Float32frombits(uint32(v))), true
	case 8:
		v, _ := ebmlReadUint(data, el, parentEnd)
		return math.Float64frombits(v), true
	}
	return 0, false
}

// blockRelativeTime reads the cluster-relative timecode of a (Simple)Block
// payload: a track-number vint, then a signed 16-bit time.
func blockRelativeTime(payload []byte) (int64, bool) {
	if len(payload) < 1 {
		return 0, false
	}
	n := ebmlVintLen(payload[0])
	if n == 0 || len(payload) < n+2 {
		return 0, false
	}
	return int64(int16(uint16(payload[n])<<8 | uint16(payload[n+1]))), true
}

// ticksToDuration converts timecode ticks to time, clamping a negative total
// to zero and refusing one too large to represent (it is then not a readable
// duration rather than a wrapped one).
func ticksToDuration(ticks, scale int64) (time.Duration, bool) {
	if ticks < 0 {
		ticks = 0
	}
	if scale > 0 && ticks > int64(math.MaxInt64)/scale {
		return time.Hour, true
	}
	return time.Duration(ticks * scale), true
}
