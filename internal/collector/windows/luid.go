//go:build windows

package windows

// luidPair is the Win32 LUID: two DWORDs, validity flag in High.
type luidPair struct {
	Low  uint32
	High uint32
}
