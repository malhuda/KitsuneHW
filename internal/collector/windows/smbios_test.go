//go:build windows

package windows

import (
	"encoding/binary"
	"testing"
)

// buildType17 builds a SMBIOS 2.8 type-17 structure: formatted area (0x28 bytes)
// followed by NUL-terminated strings and the double-NUL terminator.
func buildType17(sizeField uint16, memType, formFactor byte, speed uint16, strings []byte) []byte {
	const formattedLen = 0x28
	b := make([]byte, formattedLen)
	b[0] = 17
	b[1] = formattedLen
	binary.LittleEndian.PutUint16(b[0x0C:], sizeField)
	b[0x0E] = formFactor
	b[0x10] = 1 // device locator -> string 1
	b[0x11] = 2 // bank locator -> string 2
	b[0x12] = memType
	binary.LittleEndian.PutUint16(b[0x15:], speed)
	b[0x17] = 3 // manufacturer
	b[0x18] = 4 // serial
	b[0x1A] = 5 // part number
	// String set: Locator, Bank, Manufacturer, Serial, PartNumber, empty terminator.
	b = append(b, strings...)
	b = append(b, 0, 0)
	return b
}

func TestParseSMBIOSMemoryType17(t *testing.T) {
	strs := []byte("DIMM_A1\x00BANK0\x00Kingston\x00SN12345\x00KF3200\x00")
	struct1 := buildType17(16384, 0x1A /*DDR4*/, 0x09 /*DIMM*/, 3200, strs)

	// Empty slot (size 0) must be skipped.
	empty := buildType17(0, 0x02, 0x09, 0, []byte("DIMM_B1\x00BANK1\x00\x00\x00\x00\x00"))

	// End-of-table marker.
	end := []byte{127, 4, 0, 0, 0, 0}

	table := append(append(struct1, empty...), end...)
	dimms := parseSMBIOSMemory(table)
	if len(dimms) != 1 {
		t.Fatalf("got %d dimms, want 1: %+v", len(dimms), dimms)
	}
	d := dimms[0]
	if d.SizeBytes != 16384*1024*1024 {
		t.Fatalf("size=%d", d.SizeBytes)
	}
	if d.SpeedMTs != 3200 || d.Type != "DDR4" || d.FormFactor != "DIMM" {
		t.Fatalf("dimm=%+v", d)
	}
	if d.Manufacturer != "Kingston" || d.Serial != "SN12345" || d.PartNumber != "KF3200" || d.Locator != "DIMM_A1" || d.BankLocator != "BANK0" {
		t.Fatalf("strings=%+v", d)
	}
}

func TestParseSMBIOSMemoryExtendedSize(t *testing.T) {
	b := make([]byte, 0x28)
	b[0] = 17
	b[1] = 0x28
	binary.LittleEndian.PutUint16(b[0x0C:], 0x7FFF) // extended size
	binary.LittleEndian.PutUint32(b[0x1C:], 32768)  // MB
	b[0x0E] = 0x0D                                  // SODIMM
	b[0x12] = 0x22                                  // DDR5
	b[0x10], b[0x11] = 1, 2
	b = append(b, []byte("DIMM0\x00BANK 0\x00")...)
	b = append(b, 0, 0)

	dimms := parseSMBIOSMemory(b)
	if len(dimms) != 1 {
		t.Fatalf("got %d dimms, want 1", len(dimms))
	}
	if dimms[0].SizeBytes != 32768*1024*1024 || dimms[0].Type != "DDR5" || dimms[0].FormFactor != "SODIMM" {
		t.Fatalf("dimm=%+v", dimms[0])
	}
}

func TestParseSMBIOSMemoryTruncated(t *testing.T) {
	// A type-17 claimed length longer than the buffer must not be read.
	table := []byte{17, 0x28, 0, 0, 0, 0}
	if dimms := parseSMBIOSMemory(table); len(dimms) != 0 {
		t.Fatalf("truncated table yielded %+v", dimms)
	}
}

func TestParseType17ShortFormattedArea(t *testing.T) {
	// SMBIOS 2.1 minimum formatted length (0x15) has size, type, speed but no
	// manufacturer/serial/part-number string indices. Must decode size and type
	// without reading past the structure.
	b := make([]byte, 0x15)
	b[0] = 17
	b[1] = 0x15
	binary.LittleEndian.PutUint16(b[0x0C:], 8192) // 8 GB
	b[0x12] = 0x18                                // DDR3
	b = append(b, 0, 0)
	dimms := parseSMBIOSMemory(b)
	if len(dimms) != 1 {
		t.Fatalf("got %d dimms, want 1", len(dimms))
	}
	d := dimms[0]
	if d.SizeBytes != 8192*1024*1024 || d.Type != "DDR3" || d.Manufacturer != "" || d.PartNumber != "" {
		t.Fatalf("dimm=%+v", d)
	}
}
