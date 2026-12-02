package gledki

import "strconv"

// formatNumber returns the text of the number `v` as [writeValue] writes it.
// `ok` is false, when `v` is not a number, which writeValue writes. The fields
// of structs are written in the same way, but directly (see [writerOf]).
//
// An integer is written in decimal. Note that a byte is a uint8 and a rune is
// an int32, so 'a' is written as 97. A float is written in the shortest form,
// which gives the same float when it is read again, without an exponent: 2.50
// as 2.5 and 1e6 as 1000000. There is only one format and no options for it:
// how many digits to show, or which currency, is logic and stays in Go, which
// puts a string in the stash then.
//
// A named type, such as `type Cents int64`, is not written. Its number alone
// may mislead: 250 cents would be shown as 250.
func formatNumber(v any) (text string, ok bool) {
	switch n := v.(type) {
	case int:
		return strconv.FormatInt(int64(n), 10), true
	case int8:
		return strconv.FormatInt(int64(n), 10), true
	case int16:
		return strconv.FormatInt(int64(n), 10), true
	case int32:
		return strconv.FormatInt(int64(n), 10), true
	case int64:
		return strconv.FormatInt(n, 10), true
	case uint:
		return strconv.FormatUint(uint64(n), 10), true
	case uint8:
		return strconv.FormatUint(uint64(n), 10), true
	case uint16:
		return strconv.FormatUint(uint64(n), 10), true
	case uint32:
		return strconv.FormatUint(uint64(n), 10), true
	case uint64:
		return strconv.FormatUint(n, 10), true
	case float32:
		return strconv.FormatFloat(float64(n), 'f', -1, 32), true
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64), true
	}
	return "", false
}
