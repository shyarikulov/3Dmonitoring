package sipcall

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
)

// Rate is the telephony sample rate; every prompt is stored as 8 kHz signed 16-bit mono.
const Rate = 8000

// MaxPromptSec bounds an uploaded recording.
const MaxPromptSec = 60

// ---------- G.711 ----------

func linearToULaw(s int16) byte {
	const bias, clip = 0x84, 32635
	x := int(s)
	sign := 0
	if x < 0 {
		x = -x
		sign = 0x80
	}
	if x > clip {
		x = clip
	}
	x += bias
	exp := 7
	for mask := 0x4000; x&mask == 0 && exp > 0; mask >>= 1 {
		exp--
	}
	mant := (x >> (exp + 3)) & 0x0f
	return ^byte(sign | exp<<4 | mant)
}

func linearToALaw(s int16) byte {
	x := int(s) >> 3 // 13-bit
	mask := 0xd5
	if x < 0 {
		mask = 0x55
		x = -x - 1
	}
	var out int
	switch {
	case x < 32:
		out = x >> 1
	default:
		seg := 1
		for v := x >> 6; v > 0 && seg < 7; v >>= 1 {
			seg++
		}
		if x >= 4096 {
			x = 4095
			seg = 7
		}
		out = seg<<4 | (x>>seg)&0x0f
	}
	return byte(out ^ mask)
}

// ULawToLinear decodes one µ-law byte (used by the simulator and tests).
func ULawToLinear(u byte) int16 {
	u = ^u
	sign := u & 0x80
	exp := int(u>>4) & 0x07
	mant := int(u & 0x0f)
	x := ((mant << 3) + 0x84) << exp
	x -= 0x84
	if sign != 0 {
		return int16(-x)
	}
	return int16(x)
}

// Encode converts 8 kHz linear samples to a G.711 payload (pt 0 = PCMU, 8 = PCMA).
func Encode(pt int, pcm []int16) []byte {
	out := make([]byte, len(pcm))
	for i, s := range pcm {
		if pt == 8 {
			out[i] = linearToALaw(s)
		} else {
			out[i] = linearToULaw(s)
		}
	}
	return out
}

// ---------- prompts ----------

// AlarmTone is the built-in prompt when no recording is uploaded: three rising beeps and a
// pause, about 2.4 s. It is a plain signal, not speech.
func AlarmTone() []int16 {
	var out []int16
	beep := func(freq float64, ms int) {
		n := Rate * ms / 1000
		for i := 0; i < n; i++ {
			env := 1.0
			if fade := Rate / 100; i < fade { // 10 ms fade in/out, no clicks
				env = float64(i) / float64(fade)
			} else if i > n-fade {
				env = float64(n-i) / float64(fade)
			}
			out = append(out, int16(math.Sin(2*math.Pi*freq*float64(i)/Rate)*12000*env))
		}
	}
	silence := func(ms int) { out = append(out, make([]int16, Rate*ms/1000)...) }
	for _, f := range []float64{660, 880, 1100} {
		beep(f, 250)
		silence(120)
	}
	silence(1200)
	return out
}

// AckTone confirms an acknowledgement to the person on the phone: two short high beeps.
func AckTone() []int16 {
	var out []int16
	for k := 0; k < 2; k++ {
		for i := 0; i < Rate/8; i++ {
			out = append(out, int16(math.Sin(2*math.Pi*1400*float64(i)/Rate)*10000))
		}
		out = append(out, make([]int16, Rate/10)...)
	}
	return out
}

// DecodeWAV reads a PCM WAV (8/16/24-bit, mono or stereo, any common rate) and returns
// 8 kHz mono 16-bit samples.
func DecodeWAV(b []byte) ([]int16, error) {
	if len(b) < 44 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, errors.New("fayl WAV formatida emas")
	}
	var format, channels, bits uint16
	var rate uint32
	var data []byte
	for p := 12; p+8 <= len(b); {
		id := string(b[p : p+4])
		size := int(binary.LittleEndian.Uint32(b[p+4 : p+8]))
		p += 8
		if size < 0 || p+size > len(b) {
			size = len(b) - p // tolerate a truncated last chunk
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return nil, errors.New("WAV fmt bo'limi buzilgan")
			}
			format = binary.LittleEndian.Uint16(b[p:])
			channels = binary.LittleEndian.Uint16(b[p+2:])
			rate = binary.LittleEndian.Uint32(b[p+4:])
			bits = binary.LittleEndian.Uint16(b[p+14:])
			if format == 0xfffe && size >= 26 { // WAVE_FORMAT_EXTENSIBLE: sub-format in GUID
				format = binary.LittleEndian.Uint16(b[p+24:])
			}
		case "data":
			data = b[p : p+size]
		}
		p += size + size%2
	}
	if format != 1 {
		return nil, errors.New("faqat siqilmagan PCM WAV qabul qilinadi (MP3/ADPCM emas)")
	}
	if channels < 1 || channels > 2 || (bits != 8 && bits != 16 && bits != 24) || rate < 8000 || rate > 96000 {
		return nil, errors.New("WAV: 8–96 kHz, 8/16/24-bit, mono yoki stereo bo'lishi kerak")
	}
	if data == nil {
		return nil, errors.New("WAV faylida audio yo'q")
	}
	bps := int(bits/8) * int(channels)
	n := len(data) / bps
	if n == 0 {
		return nil, errors.New("WAV faylida audio yo'q")
	}
	if float64(n)/float64(rate) > MaxPromptSec {
		return nil, errors.New("yozuv 60 soniyadan uzun bo'lmasin")
	}
	mono := make([]float64, n)
	for i := 0; i < n; i++ {
		sum := 0.0
		for c := 0; c < int(channels); c++ {
			o := i*bps + c*int(bits/8)
			var v float64
			switch bits {
			case 8:
				v = float64(int(data[o])-128) * 256
			case 16:
				v = float64(int16(binary.LittleEndian.Uint16(data[o:])))
			case 24:
				v = float64(int32(uint32(data[o])<<8|uint32(data[o+1])<<16|uint32(data[o+2])<<24) >> 16)
			}
			sum += v
		}
		mono[i] = sum / float64(channels)
	}
	return resample(mono, int(rate)), nil
}

// resample converts to 8 kHz, averaging each output window (a box low-pass, enough for
// a voice prompt on a phone line).
func resample(in []float64, rate int) []int16 {
	if rate == Rate {
		out := make([]int16, len(in))
		for i, v := range in {
			out[i] = clamp16(v)
		}
		return out
	}
	ratio := float64(rate) / Rate
	n := int(float64(len(in)) / ratio)
	out := make([]int16, n)
	for i := 0; i < n; i++ {
		a := float64(i) * ratio
		b := a + ratio
		ia, ib := int(a), int(math.Ceil(b))
		if ib > len(in) {
			ib = len(in)
		}
		if ratio < 1 { // upsampling: linear interpolation
			j := int(a)
			f := a - float64(j)
			v := in[j]
			if j+1 < len(in) {
				v = v*(1-f) + in[j+1]*f
			}
			out[i] = clamp16(v)
			continue
		}
		sum := 0.0
		for j := ia; j < ib; j++ {
			sum += in[j]
		}
		out[i] = clamp16(sum / float64(ib-ia))
	}
	return out
}

func clamp16(v float64) int16 {
	if v > 32767 {
		return 32767
	}
	if v < -32768 {
		return -32768
	}
	return int16(v)
}

// PCMBytes / PCMFromBytes: storage format (little-endian s16).
func PCMBytes(pcm []int16) []byte {
	b := make([]byte, len(pcm)*2)
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(b[i*2:], uint16(s))
	}
	return b
}

func PCMFromBytes(b []byte) []int16 {
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	return out
}

// WAV wraps 8 kHz mono samples as a WAV file (for listening in the browser).
func WAV(pcm []int16) []byte {
	var b bytes.Buffer
	data := PCMBytes(pcm)
	w := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	w(uint32(36 + len(data)))
	b.WriteString("WAVEfmt ")
	w(uint32(16))
	w(uint16(1))
	w(uint16(1))
	w(uint32(Rate))
	w(uint32(Rate * 2))
	w(uint16(2))
	w(uint16(16))
	b.WriteString("data")
	w(uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}
