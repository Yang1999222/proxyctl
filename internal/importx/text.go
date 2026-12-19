package importx

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
	"unicode/utf8"
)

// normalizeText converts UTF-8 (with or without BOM) and UTF-16 (BOM or
// BOM-less ASCII-heavy) input to plain UTF-8, as Windows editors often save
// Clash configs as UTF-16 or with a BOM.
func normalizeText(b []byte) []byte {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return b[3:]
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return decodeUTF16(b[2:], binary.LittleEndian)
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return decodeUTF16(b[2:], binary.BigEndian)
	}
	if utf8.Valid(b) && bytes.IndexByte(b, 0) < 0 {
		return b
	}
	if len(b) >= 4 && len(b)%2 == 0 {
		if b[0] != 0 && b[1] == 0 && b[3] == 0 {
			return decodeUTF16(b, binary.LittleEndian)
		}
		if b[0] == 0 && b[1] != 0 && b[2] == 0 {
			return decodeUTF16(b, binary.BigEndian)
		}
	}
	return b
}

func decodeUTF16(b []byte, order binary.ByteOrder) []byte {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = order.Uint16(b[2*i:])
	}
	return []byte(string(utf16.Decode(u)))
}
