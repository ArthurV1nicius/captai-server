package rtmp

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// Packet é uma mensagem de áudio, vídeo ou dados repassada aos leitores.
// O payload é compartilhado entre os leitores e nunca é alterado.
type Packet struct {
	Type      uint8
	Timestamp uint32
	Payload   []byte
	Key       bool // quadro-chave de vídeo
	Header    bool // sequence header (AVC/HEVC/AAC...) ou metadados
}

type videoInfo struct {
	codec    string
	isHeader bool
	isKey    bool
	isFrame  bool // quadro codificado (não é header nem comando)
}

func fourccName(fc uint32) string {
	switch fc {
	case 0x61766331: // avc1
		return "H.264"
	case 0x68766331, 0x68657631: // hvc1, hev1
		return "HEVC"
	case 0x61763031: // av01
		return "AV1"
	case 0x76703039: // vp09
		return "VP9"
	case 0x76703038:
		return "VP8"
	case 0x6d703461: // mp4a
		return "AAC"
	case 0x4f707573: // Opus
		return "Opus"
	case 0x2e6d7033: // .mp3
		return "MP3"
	case 0x61632d33: // ac-3
		return "AC-3"
	case 0x65632d33:
		return "E-AC-3"
	case 0x664c6143: // fLaC
		return "FLAC"
	}
	b := []byte{byte(fc >> 24), byte(fc >> 16), byte(fc >> 8), byte(fc)}
	return strings.TrimSpace(string(b))
}

func parseVideo(p []byte) videoInfo {
	var vi videoInfo
	if len(p) < 1 {
		return vi
	}
	b0 := p[0]
	if b0&0x80 != 0 { // Enhanced RTMP
		frameType := (b0 >> 4) & 0x07
		pktType := b0 & 0x0f
		if len(p) >= 5 {
			vi.codec = fourccName(binary.BigEndian.Uint32(p[1:5]))
		}
		switch pktType {
		case 0: // SequenceStart
			vi.isHeader = true
		case 1, 3: // CodedFrames, CodedFramesX
			vi.isFrame = frameType != 5
			vi.isKey = frameType == 1
		case 5: // Metadata
		case 6: // Multitrack: tratar como quadro
			vi.isFrame = frameType != 5
			vi.isKey = frameType == 1
		}
		return vi
	}
	frameType := b0 >> 4
	codecID := b0 & 0x0f
	switch codecID {
	case 7:
		vi.codec = "H.264"
	case 12:
		vi.codec = "HEVC"
	case 2:
		vi.codec = "H.263"
	case 4, 5:
		vi.codec = "VP6"
	default:
		vi.codec = fmt.Sprintf("codec %d", codecID)
	}
	if frameType == 5 { // info/comando
		return vi
	}
	if (codecID == 7 || codecID == 12) && len(p) >= 2 {
		switch p[1] {
		case 0:
			vi.isHeader = true
			return vi
		case 2: // fim de sequência
			return vi
		}
	}
	vi.isFrame = true
	vi.isKey = frameType == 1
	return vi
}

type audioInfo struct {
	codec    string
	isHeader bool
}

func parseAudio(p []byte) audioInfo {
	var ai audioInfo
	if len(p) < 1 {
		return ai
	}
	fmtID := p[0] >> 4
	switch fmtID {
	case 10:
		ai.codec = "AAC"
		ai.isHeader = len(p) >= 2 && p[1] == 0
	case 2, 14:
		ai.codec = "MP3"
	case 9: // Enhanced RTMP (ExHeader)
		pktType := p[0] & 0x0f
		if len(p) >= 5 {
			ai.codec = fourccName(binary.BigEndian.Uint32(p[1:5]))
		}
		ai.isHeader = pktType == 0
	case 7, 8:
		ai.codec = "G.711"
	case 11:
		ai.codec = "Speex"
	case 0, 3:
		ai.codec = "PCM"
	case 4, 5, 6:
		ai.codec = "Nellymoser"
	default:
		ai.codec = fmt.Sprintf("codec %d", fmtID)
	}
	return ai
}

func codecFromMeta(v any) string {
	switch x := v.(type) {
	case float64:
		id := uint32(x)
		switch id {
		case 7:
			return "H.264"
		case 12:
			return "HEVC"
		case 10:
			return "AAC"
		case 2:
			return "MP3"
		}
		if id > 0xffff {
			return fourccName(id)
		}
		return ""
	case string:
		switch strings.ToLower(x) {
		case "avc1", "h264", "avc":
			return "H.264"
		case "hvc1", "hev1", "hevc", "h265":
			return "HEVC"
		case "av01":
			return "AV1"
		case "mp4a", "aac":
			return "AAC"
		}
		return x
	}
	return ""
}

// ---------------- SPS H.264 (só para largura e altura) ----------------

type bitReader struct {
	b   []byte
	pos int
}

func (r *bitReader) bit() uint32 {
	if r.pos/8 >= len(r.b) {
		r.pos++
		return 0
	}
	v := (r.b[r.pos/8] >> (7 - uint(r.pos%8))) & 1
	r.pos++
	return uint32(v)
}

func (r *bitReader) bits(n int) uint32 {
	var v uint32
	for i := 0; i < n; i++ {
		v = v<<1 | r.bit()
	}
	return v
}

func (r *bitReader) ue() uint32 {
	zeros := 0
	for r.bit() == 0 {
		zeros++
		if zeros > 31 || r.pos/8 > len(r.b) {
			return 0
		}
	}
	if zeros == 0 {
		return 0
	}
	return (1<<uint(zeros) - 1) + r.bits(zeros)
}

func (r *bitReader) se() int32 {
	v := r.ue()
	if v&1 == 1 {
		return int32((v + 1) / 2)
	}
	return -int32(v / 2)
}

func unescapeRBSP(b []byte) []byte {
	out := make([]byte, 0, len(b))
	zeros := 0
	for _, c := range b {
		if zeros >= 2 && c == 3 {
			zeros = 0
			continue
		}
		if c == 0 {
			zeros++
		} else {
			zeros = 0
		}
		out = append(out, c)
	}
	return out
}

// avcResolution lê largura e altura do AVCDecoderConfigurationRecord
// que vem no sequence header (payload do vídeo a partir do byte 5).
func avcResolution(rec []byte) (int, int, bool) {
	if len(rec) < 8 || rec[0] != 1 {
		return 0, 0, false
	}
	if rec[5]&0x1f == 0 {
		return 0, 0, false
	}
	l := int(binary.BigEndian.Uint16(rec[6:8]))
	if len(rec) < 8+l || l < 4 {
		return 0, 0, false
	}
	sps := unescapeRBSP(rec[9 : 8+l]) // pula o cabeçalho NAL
	r := &bitReader{b: sps}
	profile := r.bits(8)
	r.bits(8) // constraints
	r.bits(8) // level
	r.ue()    // sps id
	chroma := uint32(1)
	switch profile {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135:
		chroma = r.ue()
		if chroma == 3 {
			r.bit()
		}
		r.ue()
		r.ue()
		r.bit()
		if r.bit() == 1 {
			n := 8
			if chroma == 3 {
				n = 12
			}
			for i := 0; i < n; i++ {
				if r.bit() == 1 {
					size := 16
					if i >= 6 {
						size = 64
					}
					last, next := int32(8), int32(8)
					for j := 0; j < size; j++ {
						if next != 0 {
							next = (last + r.se() + 256) % 256
						}
						if next != 0 {
							last = next
						}
					}
				}
			}
		}
	}
	r.ue() // log2_max_frame_num
	switch r.ue() {
	case 0:
		r.ue()
	case 1:
		r.bit()
		r.se()
		r.se()
		n := r.ue()
		for i := uint32(0); i < n && i < 256; i++ {
			r.se()
		}
	}
	r.ue()  // max_num_ref_frames
	r.bit() // gaps
	wmbs := r.ue() + 1
	hmap := r.ue() + 1
	frameMbsOnly := r.bit()
	if frameMbsOnly == 0 {
		r.bit()
	}
	r.bit()
	var cl, cr, ct, cb uint32
	if r.bit() == 1 {
		cl, cr, ct, cb = r.ue(), r.ue(), r.ue(), r.ue()
	}
	subW, subH := uint32(2), uint32(2)
	switch chroma {
	case 0:
		subW, subH = 1, 1
	case 2:
		subH = 1
	case 3:
		subW, subH = 1, 1
	}
	cropX := subW
	cropY := subH * (2 - frameMbsOnly)
	if chroma == 0 {
		cropX, cropY = 1, 2-frameMbsOnly
	}
	w := int(wmbs*16) - int((cl+cr)*cropX)
	h := int((2-frameMbsOnly)*hmap*16) - int((ct+cb)*cropY)
	if w <= 0 || h <= 0 || w > 16384 || h > 16384 {
		return 0, 0, false
	}
	return w, h, true
}

// parseMetadata lê os campos que interessam do onMetaData.
func parseMetadata(m map[string]any, info *StreamInfo) {
	if v, ok := asNumber(m["width"]); ok && v > 0 {
		info.Width = int(v)
	}
	if v, ok := asNumber(m["height"]); ok && v > 0 {
		info.Height = int(v)
	}
	for _, k := range []string{"framerate", "videoframerate", "fps"} {
		if v, ok := asNumber(m[k]); ok && v > 0 && !math.IsInf(v, 0) {
			info.FPS = v
			break
		}
	}
	if c := codecFromMeta(m["videocodecid"]); c != "" && info.VideoCodec == "" {
		info.VideoCodec = c
	}
	if c := codecFromMeta(m["audiocodecid"]); c != "" && info.AudioCodec == "" {
		info.AudioCodec = c
	}
	if e := asString(m["encoder"]); e != "" {
		info.Encoder = e
	}
}
