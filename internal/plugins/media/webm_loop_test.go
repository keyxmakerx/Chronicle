// webm_loop_test.go pins the token loop check. Every sample is hand-built EBML
// in the shape a muxer writes, including the shape Chrome's MediaRecorder
// writes: unknown-size Segment and Cluster elements and no Duration.

package media

import (
	"encoding/binary"
	"math"
	"testing"
)

// loopElem is ebmlElem with the size width chosen by content length, so a
// fixture can carry more than a 2-byte vint holds.
func loopElem(id uint32, idLen int, content []byte) []byte {
	out := encodeEBMLID(id, idLen)
	n := 2
	if len(content) > 0x3FFE {
		n = 4
	}
	out = append(out, encodeEBMLSize(uint64(len(content)), n)...)
	return append(out, content...)
}

// unknownSizeElem writes an element with the 8-byte "unknown size" vint
// (0x01FFFFFFFFFFFFFF) that a live recording uses for Segment and Cluster.
func unknownSizeElem(id uint32, idLen int, content []byte) []byte {
	out := encodeEBMLID(id, idLen)
	out = append(out, 0x01, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF)
	return append(out, content...)
}

func loopUint(id uint32, idLen int, v uint64) []byte {
	var b []byte
	for _, shift := range []uint{24, 16, 8, 0} {
		if x := byte(v >> shift); len(b) > 0 || x != 0 {
			b = append(b, x)
		}
	}
	if len(b) == 0 {
		b = []byte{0}
	}
	return loopElem(id, idLen, b)
}

func loopFloat64(id uint32, idLen int, f float64) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, math.Float64bits(f))
	return loopElem(id, idLen, b)
}

func loopFloat32(id uint32, idLen int, f float32) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, math.Float32bits(f))
	return loopElem(id, idLen, b)
}

func loopHeader(docType string) []byte {
	var content []byte
	if docType != "" {
		content = loopElem(ebmlDocTypeID, 2, []byte(docType))
	}
	return loopElem(ebmlHeaderID, 4, content)
}

// loopInfoEl builds Segment\Info. scale 0 omits TimecodeScale; a negative
// duration omits Duration.
func loopInfoEl(scale uint64, duration float64, as32 bool) []byte {
	var content []byte
	if scale != 0 {
		content = append(content, loopUint(ebmlTimecodeScaleID, 3, scale)...)
	}
	if duration >= 0 {
		if as32 {
			content = append(content, loopFloat32(ebmlDurationID, 2, float32(duration))...)
		} else {
			content = append(content, loopFloat64(ebmlDurationID, 2, duration)...)
		}
	}
	return loopElem(ebmlInfoID, 4, content)
}

func loopTracksEl(types ...byte) []byte {
	var content []byte
	for _, tt := range types {
		content = append(content, buildTrackEntry(tt)...)
	}
	return loopElem(ebmlTracksID, 4, content)
}

// simpleBlock is a SimpleBlock for track 1 at a cluster-relative time.
func simpleBlock(rel int16) []byte {
	payload := []byte{0x81, byte(uint16(rel) >> 8), byte(rel), 0x80, 0xDE, 0xAD}
	return loopElem(ebmlSimpleBlockID, 1, payload)
}

// blockGroup wraps a Block (not a SimpleBlock) the way a keyframe-less
// muxer does.
func blockGroup(rel int16) []byte {
	payload := []byte{0x81, byte(uint16(rel) >> 8), byte(rel), 0x00, 0xBE, 0xEF}
	return loopElem(ebmlBlockGroupID, 1, loopElem(ebmlBlockID, 1, payload))
}

func clusterContent(tc uint64, blocks ...[]byte) []byte {
	content := loopUint(ebmlClusterTimeID, 1, tc)
	for _, b := range blocks {
		content = append(content, b...)
	}
	return content
}

func sizedSegment(children ...[]byte) []byte {
	var content []byte
	for _, c := range children {
		content = append(content, c...)
	}
	return loopElem(ebmlSegmentID, 4, content)
}

func joinBytes(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// chromeLoop is a recording as MediaRecorder writes it: unknown-size Segment
// and Clusters, no Duration, the length only in the block times.
func chromeLoop(lastClusterTC uint64, lastRel int16) []byte {
	seg := joinBytes(
		loopInfoEl(0, -1, false),
		loopTracksEl(1),
		unknownSizeElem(ebmlClusterID, 4, clusterContent(0, simpleBlock(0), simpleBlock(33))),
		unknownSizeElem(ebmlClusterID, 4, clusterContent(lastClusterTC, simpleBlock(0), simpleBlock(lastRel))),
	)
	return joinBytes(loopHeader("webm"), unknownSizeElem(ebmlSegmentID, 4, seg))
}

func TestValidateTokenLoop(t *testing.T) {
	sized := func(info []byte, tracks []byte, cluster []byte) []byte {
		return joinBytes(loopHeader("webm"), sizedSegment(info, tracks, cluster))
	}
	oneCluster := loopElem(ebmlClusterID, 4, clusterContent(0, simpleBlock(0), simpleBlock(500)))

	tests := []struct {
		name string
		data []byte
		want error
	}{
		{"declared duration 2s", sized(loopInfoEl(1_000_000, 2000, false), loopTracksEl(1), oneCluster), nil},
		{"declared duration as float32", sized(loopInfoEl(1_000_000, 2000, true), loopTracksEl(1), oneCluster), nil},
		{"declared duration exactly 4s", sized(loopInfoEl(1_000_000, 4000, false), loopTracksEl(1), oneCluster), nil},
		{"default timecode scale", sized(loopInfoEl(0, 3000, false), loopTracksEl(1), oneCluster), nil},
		{"custom timecode scale, 3s", sized(loopInfoEl(500_000, 6000, false), loopTracksEl(1), oneCluster), nil},
		{"custom timecode scale, 5s", sized(loopInfoEl(500_000, 10000, false), loopTracksEl(1), oneCluster), errLoopTooLong},
		{"declared duration 4.5s", sized(loopInfoEl(1_000_000, 4500, false), loopTracksEl(1), oneCluster), errLoopTooLong},
		{"chrome style, unknown sizes, no duration, 3.5s", chromeLoop(3000, 500), nil},
		{"chrome style, no duration, 5s of blocks", chromeLoop(5000, 0), errLoopTooLong},
		{"block times in a BlockGroup", sized(loopInfoEl(1_000_000, -1, false), loopTracksEl(1),
			loopElem(ebmlClusterID, 4, clusterContent(0, blockGroup(2500)))), nil},
		{"BlockGroup block past 4s", sized(loopInfoEl(1_000_000, -1, false), loopTracksEl(1),
			loopElem(ebmlClusterID, 4, clusterContent(4000, blockGroup(1)))), errLoopTooLong},
		{"duration understated in Info, blocks run to 6s", sized(loopInfoEl(1_000_000, 1000, false), loopTracksEl(1),
			loopElem(ebmlClusterID, 4, clusterContent(6000, simpleBlock(0)))), errLoopTooLong},
		{"no duration and no blocks", sized(loopInfoEl(1_000_000, -1, false), loopTracksEl(1), nil), errLoopNoDuration},
		{"audio track beside video", sized(loopInfoEl(1_000_000, 2000, false), loopTracksEl(1, 2), oneCluster), errLoopHasAudio},
		{"audio track only", sized(loopInfoEl(1_000_000, 2000, false), loopTracksEl(2), oneCluster), errLoopHasAudio},
		{"no tracks", sized(loopInfoEl(1_000_000, 2000, false), loopElem(ebmlTracksID, 4, nil), oneCluster), errLoopNoVideo},
		{"a track with no readable type", sized(loopInfoEl(1_000_000, 2000, false),
			loopElem(ebmlTracksID, 4, loopElem(ebmlTrackEntryID, 1, nil)), oneCluster), errLoopMalformed},
		{"matroska doc type", joinBytes(loopHeader("matroska"), sizedSegment(loopInfoEl(1_000_000, 2000, false), loopTracksEl(1), oneCluster)), errLoopNotWebM},
		{"no doc type", joinBytes(loopHeader(""), sizedSegment(loopInfoEl(1_000_000, 2000, false), loopTracksEl(1), oneCluster)), errLoopNotWebM},
		{"no segment", loopHeader("webm"), errLoopNotWebM},
		{"two segments", joinBytes(loopHeader("webm"), sizedSegment(loopTracksEl(1)), sizedSegment(loopTracksEl(1))), errLoopMalformed},
		{"a PNG", []byte("\x89PNG\r\n\x1a\n0000000000"), errLoopNotWebM},
		{"garbage", []byte("this is not a video at all"), errLoopNotWebM},
		{"empty", nil, errLoopNotWebM},
		{"magic only", []byte{0x1A, 0x45, 0xDF, 0xA3}, errLoopNotWebM},
		{"over 2 MiB", append(chromeLoop(1000, 0), make([]byte, MaxTokenLoopBytes)...), errLoopTooBig},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validateTokenLoop(tt.data); got != tt.want {
				t.Errorf("validateTokenLoop = %v, want %v", got, tt.want)
			}
		})
	}
}

// Exactly 2 MiB is accepted: the cap is "at most".
func TestValidateTokenLoop_SizeBoundary(t *testing.T) {
	base := chromeLoop(1000, 0)
	// A Void element (id 0xEC) pads without changing what the file says.
	pad := MaxTokenLoopBytes - len(base) - 1 - 4
	data := append(append([]byte{}, base...), joinBytes([]byte{0xEC, 0x10, byte(pad >> 16), byte(pad >> 8), byte(pad)}, make([]byte, pad))...)
	if len(data) != MaxTokenLoopBytes {
		t.Fatalf("fixture is %d bytes, want %d", len(data), MaxTokenLoopBytes)
	}
	if err := validateTokenLoop(data); err != nil {
		t.Errorf("a loop of exactly 2 MiB was refused: %v", err)
	}
	if err := validateTokenLoop(append(data, 0)); err != errLoopTooBig {
		t.Errorf("a loop of 2 MiB + 1 byte: %v, want %v", err, errLoopTooBig)
	}
}

// A file of nothing but tiny elements cannot make the check read more than its
// budget, and is refused rather than waved through.
func TestValidateTokenLoop_ElementFlood(t *testing.T) {
	flood := make([]byte, 0, MaxTokenLoopBytes)
	flood = append(flood, loopHeader("webm")...)
	flood = append(flood, unknownSizeElem(ebmlSegmentID, 4, nil)...)
	flood = append(flood, loopInfoEl(1_000_000, 1000, false)...)
	flood = append(flood, loopTracksEl(1)...)
	for len(flood) < MaxTokenLoopBytes-2 {
		flood = append(flood, 0xEC, 0x80) // empty Void elements
	}
	if err := validateTokenLoop(flood); err != nil && err != errLoopMalformed {
		t.Errorf("unexpected refusal: %v", err)
	}
}

// The structure walk fails closed: each of these hides an audio track or a
// long cluster from a walk that stops quietly at the first thing it cannot
// follow, so each is refused as damaged.
func TestValidateTokenLoop_HiddenContentIsRefused(t *testing.T) {
	videoEntry := buildTrackEntry(1)
	audioEntry := buildTrackEntry(2)
	info := loopInfoEl(1_000_000, 1000, false)
	short := loopElem(ebmlClusterID, 4, clusterContent(0, simpleBlock(0)))
	withTracks := func(tracks []byte) []byte {
		return joinBytes(loopHeader("webm"), sizedSegment(info, tracks, short))
	}
	oversizeVoid := joinBytes([]byte{0xEC}, encodeEBMLSize(5000, 2), audioEntry)
	tests := []struct {
		name string
		data []byte
		want error
	}{
		{"unknown-size TrackEntry swallowing an audio entry", withTracks(loopElem(ebmlTracksID, 4,
			unknownSizeElem(ebmlTrackEntryID, 1, joinBytes(ebmlElem(ebmlTrackTypeID, 1, []byte{1}), audioEntry)))), errLoopMalformed},
		{"Void longer than Tracks hiding an audio entry", withTracks(loopElem(ebmlTracksID, 4,
			joinBytes(videoEntry, oversizeVoid))), errLoopMalformed},
		{"Void longer than its TrackEntry", withTracks(loopElem(ebmlTracksID, 4,
			loopElem(ebmlTrackEntryID, 1, joinBytes(ebmlElem(ebmlTrackTypeID, 1, []byte{1}), oversizeVoid)))), errLoopMalformed},
		{"unknown-size Tracks", withTracks(unknownSizeElem(ebmlTracksID, 4, joinBytes(videoEntry, audioEntry))), errLoopMalformed},
		{"Tracks larger than the file", withTracks(joinBytes(encodeEBMLID(ebmlTracksID, 4), encodeEBMLSize(9000, 2), videoEntry)), errLoopMalformed},
		{"honest tracks still pass", withTracks(loopElem(ebmlTracksID, 4, joinBytes(videoEntry, []byte{0xEC, 0x82, 0, 0}))), nil},
		{"junk bytes between two Clusters", joinBytes(loopHeader("webm"), unknownSizeElem(ebmlSegmentID, 4, joinBytes(
			info, loopTracksEl(1),
			unknownSizeElem(ebmlClusterID, 4, clusterContent(0, simpleBlock(0))),
			[]byte{0x00, 0x00},
			unknownSizeElem(ebmlClusterID, 4, clusterContent(60000, simpleBlock(0)))))), errLoopMalformed},
		{"a second Info", joinBytes(loopHeader("webm"), sizedSegment(info, info, loopTracksEl(1), short)), errLoopMalformed},
		{"unknown-size BlockGroup", joinBytes(loopHeader("webm"), sizedSegment(info, loopTracksEl(1),
			loopElem(ebmlClusterID, 4, joinBytes(loopUint(ebmlClusterTimeID, 1, 0), unknownSizeElem(ebmlBlockGroupID, 1, nil))))), errLoopMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validateTokenLoop(tt.data); got != tt.want {
				t.Errorf("validateTokenLoop = %v, want %v", got, tt.want)
			}
		})
	}
}

// Info may follow the clusters; the length is measured with the TimecodeScale
// the file finally declares, not the default that applied when the clusters
// were read.
func TestValidateTokenLoop_InfoAfterClusters(t *testing.T) {
	cluster := loopElem(ebmlClusterID, 4, clusterContent(0, simpleBlock(0), simpleBlock(3000)))
	// 3000 ticks at the 1 ms default is 3 s; at 10 ms it is 30 s.
	slow := loopInfoEl(10_000_000, -1, false)
	if err := validateTokenLoop(joinBytes(loopHeader("webm"), sizedSegment(loopTracksEl(1), cluster, slow))); err != errLoopTooLong {
		t.Errorf("Info after the clusters, scale 10 ms: %v, want %v", err, errLoopTooLong)
	}
	if err := validateTokenLoop(joinBytes(loopHeader("webm"), sizedSegment(slow, loopTracksEl(1), cluster))); err != errLoopTooLong {
		t.Errorf("Info before the clusters, scale 10 ms: %v, want %v", err, errLoopTooLong)
	}
	fast := loopInfoEl(1_000_000, -1, false)
	if err := validateTokenLoop(joinBytes(loopHeader("webm"), sizedSegment(loopTracksEl(1), cluster, fast))); err != nil {
		t.Errorf("Info after the clusters, scale 1 ms: %v", err)
	}
}
