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
	// its files are measured. It is kept in ticks and scaled once at the end:
	// Info may come after the clusters, so the TimecodeScale is not final
	// until the whole file is read.
	observedTicks int64
	observed      time.Duration
	haveObserved  bool
	sawInfo       bool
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
			// A file whose very first element is unreadable is not a WebM;
			// an unreadable element anywhere later means the walk lost its
			// place, and everything after it (a second Cluster, an audio
			// track) would go unchecked, so the file is refused, not cut short.
			if pos == 0 {
				return info, errLoopNotWebM
			}
			return info, errLoopMalformed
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
			if el.unknownSize {
				return info, errLoopMalformed
			}
			pos = el.contentPos
			continue
		}

		// Only Segment and Cluster may have no declared end (a live recording
		// writes them so); on any other element the next one could not be
		// located, and a hidden track or block could sit inside it.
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
			if info.sawInfo {
				return info, errLoopMalformed
			}
			info.sawInfo = true
			if d, ok := readLoopInfoElement(data, el, end, &budget, &scale); ok {
				info.declared, info.haveDeclared = d, true
			}
		case ebmlTracksID:
			if el.contentSize > uint64(len(data)-el.contentPos) {
				return info, errLoopMalformed
			}
			if !readLoopTracks(data, el, end, &budget, &info) {
				return info, errLoopMalformed
			}
		case ebmlClusterTimeID:
			if v, ok := ebmlReadUint(data, el, end); ok && v <= math.MaxInt64 {
				clusterTime = int64(v)
			}
		case ebmlSimpleBlockID, ebmlBlockID:
			if rel, ok := blockRelativeTime(data[el.contentPos:end]); ok {
				if t := max(clusterTime+rel, 0); !info.haveObserved || t > info.observedTicks {
					info.observedTicks, info.haveObserved = t, true
				}
			}
		}
		pos = end
	}
	if !sawSegment {
		return info, errLoopNotWebM
	}
	if info.haveObserved {
		info.observed, _ = ticksToDuration(info.observedTicks, scale)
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

// readLoopTracks counts each kind of track. The walk is strict: inside Tracks
// and inside every TrackEntry the elements must tile the parent exactly, with
// no unknown size, no element running past its parent and no unreadable
// header. Anything else reports false, because the unread remainder could hold
// the audio track (a Void with an oversize length, or an unknown-size entry
// swallowing the next one, are the ways to hide it).
func readLoopTracks(data []byte, tracks ebmlElement, parentEnd int, budget *int, info *loopInfo) bool {
	end := tracks.contentPos + int(tracks.contentSize)
	if end > parentEnd {
		return false
	}
	return loopWalkExact(data, tracks.contentPos, end, budget, func(entry ebmlElement, entryEnd int) bool {
		if entry.id != ebmlTrackEntryID {
			return true
		}
		typeSeen := false
		ok := loopWalkExact(data, entry.contentPos, entryEnd, budget, func(field ebmlElement, fieldEnd int) bool {
			if field.id != ebmlTrackTypeID {
				return true
			}
			v, ok := ebmlReadUint(data, field, entryEnd)
			if !ok || typeSeen {
				return false
			}
			typeSeen = true
			switch v {
			case ebmlTrackTypeVideo:
				info.videoTracks++
			case ebmlTrackTypeAudio:
				info.audioTracks++
			default:
				info.otherTracks++
			}
			return true
		})
		return ok && typeSeen
	})
}

// loopWalkExact visits the children of [pos, end) and reports whether they
// tile it exactly: every header readable, no unknown size, every child inside
// the parent, and the last child ending at end.
func loopWalkExact(data []byte, pos, end int, budget *int, visit func(el ebmlElement, elEnd int) bool) bool {
	if end > len(data) {
		return false
	}
	for pos < end {
		if *budget <= 0 {
			return false
		}
		*budget--
		el, ok := readEBMLElement(data, pos)
		if !ok || el.unknownSize || el.contentPos > end || el.contentSize > uint64(end-el.contentPos) {
			return false
		}
		elEnd := el.contentPos + int(el.contentSize)
		if !visit(el, elEnd) {
			return false
		}
		pos = elEnd
	}
	return pos == end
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
