package rtmp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
)

// Tipos AMF0 usados pelo RTMP.
const (
	amfNumber      = 0x00
	amfBoolean     = 0x01
	amfString      = 0x02
	amfObject      = 0x03
	amfNull        = 0x05
	amfUndefined   = 0x06
	amfReference   = 0x07
	amfECMAArray   = 0x08
	amfObjectEnd   = 0x09
	amfStrictArray = 0x0a
	amfDate        = 0x0b
	amfLongString  = 0x0c
	amfUnsupported = 0x0d
)

// Pair é um par chave/valor de um objeto AMF0 com ordem preservada.
type Pair struct {
	K string
	V any
}

// Obj é um objeto AMF0 com ordem de chaves preservada (para codificar).
type Obj []Pair

var errAMF = errors.New("amf0: dados inválidos")

// amfEncode codifica os valores em sequência.
func amfEncode(vals ...any) []byte {
	var b bytes.Buffer
	for _, v := range vals {
		amfWrite(&b, v)
	}
	return b.Bytes()
}

func amfWriteString16(b *bytes.Buffer, s string) {
	var l [2]byte
	binary.BigEndian.PutUint16(l[:], uint16(len(s)))
	b.Write(l[:])
	b.WriteString(s)
}

func amfWrite(b *bytes.Buffer, v any) {
	switch x := v.(type) {
	case nil:
		b.WriteByte(amfNull)
	case float64:
		b.WriteByte(amfNumber)
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], math.Float64bits(x))
		b.Write(n[:])
	case int:
		amfWrite(b, float64(x))
	case uint32:
		amfWrite(b, float64(x))
	case bool:
		b.WriteByte(amfBoolean)
		if x {
			b.WriteByte(1)
		} else {
			b.WriteByte(0)
		}
	case string:
		if len(x) > 0xffff {
			b.WriteByte(amfLongString)
			var l [4]byte
			binary.BigEndian.PutUint32(l[:], uint32(len(x)))
			b.Write(l[:])
			b.WriteString(x)
		} else {
			b.WriteByte(amfString)
			amfWriteString16(b, x)
		}
	case Obj:
		b.WriteByte(amfObject)
		for _, p := range x {
			amfWriteString16(b, p.K)
			amfWrite(b, p.V)
		}
		b.Write([]byte{0, 0, amfObjectEnd})
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		o := make(Obj, 0, len(keys))
		for _, k := range keys {
			o = append(o, Pair{k, x[k]})
		}
		amfWrite(b, o)
	case []any:
		b.WriteByte(amfStrictArray)
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(len(x)))
		b.Write(l[:])
		for _, e := range x {
			amfWrite(b, e)
		}
	default:
		b.WriteByte(amfUndefined)
	}
}

// amfDecodeAll decodifica todos os valores AMF0 do payload. Em caso de erro,
// devolve os valores já lidos junto com o erro.
func amfDecodeAll(p []byte) ([]any, error) {
	r := bytes.NewReader(p)
	var vals []any
	for r.Len() > 0 {
		v, err := amfRead(r, 0)
		if err != nil {
			return vals, err
		}
		vals = append(vals, v)
	}
	return vals, nil
}

func readString16(r *bytes.Reader) (string, error) {
	var l [2]byte
	if _, err := io.ReadFull(r, l[:]); err != nil {
		return "", err
	}
	n := int(binary.BigEndian.Uint16(l[:]))
	if n > r.Len() {
		return "", errAMF
	}
	s := make([]byte, n)
	_, err := io.ReadFull(r, s)
	return string(s), err
}

func readProps(r *bytes.Reader, depth int) (map[string]any, error) {
	m := map[string]any{}
	for {
		k, err := readString16(r)
		if err != nil {
			return m, err
		}
		if k == "" {
			t, err := r.ReadByte()
			if err != nil {
				return m, err
			}
			if t == amfObjectEnd {
				return m, nil
			}
			// chave vazia com valor: aceitar e continuar
			if err := r.UnreadByte(); err != nil {
				return m, err
			}
		}
		v, err := amfRead(r, depth+1)
		if err != nil {
			return m, err
		}
		m[k] = v
	}
}

func amfRead(r *bytes.Reader, depth int) (any, error) {
	if depth > 32 {
		return nil, errAMF
	}
	t, err := r.ReadByte()
	if err != nil {
		return nil, err
	}
	switch t {
	case amfNumber:
		var n [8]byte
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return nil, err
		}
		return math.Float64frombits(binary.BigEndian.Uint64(n[:])), nil
	case amfBoolean:
		b, err := r.ReadByte()
		return b != 0, err
	case amfString:
		return readString16(r)
	case amfObject:
		return readProps(r, depth)
	case amfNull, amfUndefined, amfUnsupported:
		return nil, nil
	case amfReference:
		var n [2]byte
		_, err := io.ReadFull(r, n[:])
		return nil, err
	case amfECMAArray:
		var n [4]byte
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return nil, err
		}
		return readProps(r, depth)
	case amfStrictArray:
		var n [4]byte
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return nil, err
		}
		cnt := int(binary.BigEndian.Uint32(n[:]))
		if cnt > r.Len() {
			return nil, errAMF
		}
		arr := make([]any, 0, cnt)
		for i := 0; i < cnt; i++ {
			v, err := amfRead(r, depth+1)
			if err != nil {
				return arr, err
			}
			arr = append(arr, v)
		}
		return arr, nil
	case amfDate:
		var n [10]byte
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return nil, err
		}
		return math.Float64frombits(binary.BigEndian.Uint64(n[:8])), nil
	case amfLongString:
		var n [4]byte
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return nil, err
		}
		l := int(binary.BigEndian.Uint32(n[:]))
		if l > r.Len() {
			return nil, errAMF
		}
		s := make([]byte, l)
		_, err := io.ReadFull(r, s)
		return string(s), err
	default:
		return nil, fmt.Errorf("amf0: tipo %d não suportado", t)
	}
}

// helpers para ler valores decodificados

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}
