package role

import (
	"database/sql/driver"
	"fmt"
	"strings"
)

const permissionBitWidth = 128

// PermissionSet holds 128 permission bits as two uint64 words (high, low).
type PermissionSet [2]uint64

// Scan implements sql.Scanner for PostgreSQL bit(128).
func (p *PermissionSet) Scan(src interface{}) error {
	if src == nil {
		*p = PermissionSet{}
		return nil
	}
	var s string
	switch v := src.(type) {
	case string:
		s = v
	case []byte:
		s = string(v)
	default:
		return fmt.Errorf("role: PermissionSet Scan: unsupported type %T", src)
	}
	return p.fromBitString(s)
}

// Value implements driver.Valuer for PostgreSQL bit(128).
func (p PermissionSet) Value() (driver.Value, error) {
	return p.toBitString(), nil
}

func (p *PermissionSet) fromBitString(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		*p = PermissionSet{}
		return nil
	}
	if len(s) > permissionBitWidth {
		return fmt.Errorf("role: bit string length %d exceeds %d", len(s), permissionBitWidth)
	}
	if len(s) < permissionBitWidth {
		s = strings.Repeat("0", permissionBitWidth-len(s)) + s
	}
	high, err := parseBitWord(s[:64])
	if err != nil {
		return err
	}
	low, err := parseBitWord(s[64:])
	if err != nil {
		return err
	}
	p[0] = high
	p[1] = low
	return nil
}

func (p PermissionSet) toBitString() string {
	var b strings.Builder
	b.Grow(permissionBitWidth)
	writeBitWord(&b, p[0], 64)
	writeBitWord(&b, p[1], 64)
	return b.String()
}

func parseBitWord(s string) (uint64, error) {
	var n uint64
	for i := 0; i < len(s); i++ {
		n <<= 1
		switch s[i] {
		case '0':
		case '1':
			n |= 1
		default:
			return 0, fmt.Errorf("role: invalid bit character %q", s[i])
		}
	}
	return n, nil
}

func writeBitWord(b *strings.Builder, word uint64, width int) {
	for i := width - 1; i >= 0; i-- {
		if (word>>uint(i))&1 == 1 {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
}
