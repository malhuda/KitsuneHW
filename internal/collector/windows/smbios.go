//go:build windows

package windows

import (
	"encoding/binary"
	"fmt"
	"strings"
	"unsafe"

	"kitsunehw/internal/domain"
)

// Memory module inventory from the SMBIOS memory device table (type 17), read
// through GetSystemFirmwareTable('RSMB'): documented, unprivileged, read-only.
// Nothing here is a live sensor; a DIMM's speed and size are static.

const smbiosRawHeaderSize = 8

var (
	procGetSystemFirmwareTable = kernel32.NewProc("GetSystemFirmwareTable")
	smbiosProviderSignature    = uint32('R')<<24 | uint32('S')<<16 | uint32('M')<<8 | uint32('B')
)

// dimmInfo is one populated SMBIOS type-17 memory device.
type dimmInfo struct {
	Locator       string
	BankLocator   string
	SizeBytes     uint64
	SpeedMTs      uint32
	ConfiguredMTs uint32
	Type          string
	FormFactor    string
	Manufacturer  string
	PartNumber    string
	Serial        string
}

// readSMBIOSTable returns the raw SMBIOS structure table (header stripped).
func readSMBIOSTable() ([]byte, error) {
	size, _, callErr := procGetSystemFirmwareTable.Call(uintptr(smbiosProviderSignature), 0, 0, 0)
	if size == 0 {
		return nil, fmt.Errorf("GetSystemFirmwareTable(RSMB) size query failed: %v", callErr)
	}
	buf := make([]byte, size)
	r, _, err := procGetSystemFirmwareTable.Call(
		uintptr(smbiosProviderSignature), 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
	)
	if r == 0 {
		return nil, fmt.Errorf("GetSystemFirmwareTable(RSMB) failed: %v", err)
	}
	n := int(r)
	if n < smbiosRawHeaderSize || n > len(buf) {
		return nil, fmt.Errorf("GetSystemFirmwareTable(RSMB) returned %d bytes", n)
	}
	// RawSMBIOSData: CallingMethod, MajorVersion, MinorVersion, DmiRevision,
	// Length (4). The structure table follows the 8-byte header.
	length := int(binary.LittleEndian.Uint32(buf[4:8]))
	end := smbiosRawHeaderSize + length
	if length <= 0 || end > n {
		end = n
	}
	return buf[smbiosRawHeaderSize:end], nil
}

// parseSMBIOSMemory walks the structure table and returns populated type-17
// devices. Empty slots (size 0) are skipped. The table is untrusted input:
// every field offset is bounds-checked against the structure length.
func parseSMBIOSMemory(table []byte) []dimmInfo {
	var out []dimmInfo
	i := 0
	for i+4 <= len(table) {
		typ := table[i]
		length := int(table[i+1])
		if length < 4 || i+length > len(table) {
			break
		}
		formatted := table[i : i+length]
		// Strings follow the formatted area, terminated by a double NUL.
		strStart := i + length
		strEnd := len(table)
		for j := strStart; j+1 < len(table); j++ {
			if table[j] == 0 && table[j+1] == 0 {
				strEnd = j
				break
			}
		}
		strs := splitSMBIOSStrings(table[strStart:strEnd])
		if typ == 17 {
			if d, ok := parseType17(formatted, strs); ok {
				out = append(out, d)
			}
		}
		// Advance past the formatted area and the double-NUL terminator.
		next := strEnd + 2
		if next <= i {
			break
		}
		i = next
	}
	return out
}

func splitSMBIOSStrings(b []byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(b); i++ {
		if b[i] == 0 {
			out = append(out, string(b[start:i]))
			start = i + 1
		}
	}
	if start < len(b) {
		out = append(out, string(b[start:]))
	}
	return out
}

func smbiosString(strs []string, idx byte) string {
	if idx == 0 || int(idx) > len(strs) {
		return ""
	}
	return strings.TrimSpace(strs[idx-1])
}

// parseType17 decodes a SMBIOS 2.1+ Memory Device structure (type 17), including
// the 2.7+ extended size and configured speed fields when the length covers them.
func parseType17(b []byte, strs []string) (dimmInfo, bool) {
	if len(b) < 0x15 {
		return dimmInfo{}, false
	}
	var d dimmInfo
	size := binary.LittleEndian.Uint16(b[0x0C:])
	switch {
	case size == 0xFFFF: // unknown, treat as not enumerable
		return dimmInfo{}, false
	case size == 0x7FFF: // extended size, in MB, at 0x1C (2.7+)
		if len(b) < 0x20 {
			return dimmInfo{}, false
		}
		d.SizeBytes = uint64(binary.LittleEndian.Uint32(b[0x1C:])) * 1024 * 1024
	case size&0x8000 != 0: // size in KB
		d.SizeBytes = uint64(size&0x7FFF) * 1024
	default: // size in MB
		d.SizeBytes = uint64(size) * 1024 * 1024
	}
	if d.SizeBytes == 0 {
		return dimmInfo{}, false // empty slot
	}
	d.FormFactor = formFactorName(b[0x0E])
	d.Locator = smbiosString(strs, b[0x10])
	d.BankLocator = smbiosString(strs, b[0x11])
	d.Type = memoryTypeName(b[0x12])
	if len(b) >= 0x17 {
		d.SpeedMTs = uint32(binary.LittleEndian.Uint16(b[0x15:]))
	}
	if len(b) >= 0x19 {
		d.Manufacturer = smbiosString(strs, b[0x17])
		d.Serial = smbiosString(strs, b[0x18])
	}
	if len(b) >= 0x1B {
		d.PartNumber = smbiosString(strs, b[0x1A])
	}
	if len(b) >= 0x22 {
		if cfg := binary.LittleEndian.Uint16(b[0x20:]); cfg != 0 {
			d.ConfiguredMTs = uint32(cfg)
		}
	}
	return d, true
}

func memoryTypeName(t byte) string {
	switch t {
	case 0x01:
		return "Other"
	case 0x02:
		return "Unknown"
	case 0x03:
		return "DRAM"
	case 0x0F:
		return "SDRAM"
	case 0x11:
		return "RDRAM"
	case 0x12:
		return "DDR"
	case 0x13:
		return "DDR2"
	case 0x14:
		return "DDR2 FB-DIMM"
	case 0x18:
		return "DDR3"
	case 0x1A:
		return "DDR4"
	case 0x1D:
		return "LPDDR"
	case 0x1E:
		return "LPDDR2"
	case 0x1F:
		return "LPDDR3"
	case 0x20:
		return "LPDDR4"
	case 0x21:
		return "HBM"
	case 0x22:
		return "DDR5"
	case 0x23:
		return "LPDDR5"
	case 0x24:
		return "HBM3"
	}
	return fmt.Sprintf("unknown(0x%02X)", t)
}

func formFactorName(f byte) string {
	switch f {
	case 0x01:
		return "Other"
	case 0x02:
		return "Unknown"
	case 0x03:
		return "SIMM"
	case 0x04:
		return "SIP"
	case 0x05:
		return "Chip"
	case 0x06:
		return "DIP"
	case 0x07:
		return "ZIP"
	case 0x08:
		return "Proprietary Card"
	case 0x09:
		return "DIMM"
	case 0x0A:
		return "TSOP"
	case 0x0B:
		return "Row Of Chips"
	case 0x0C:
		return "RIMM"
	case 0x0D:
		return "SODIMM"
	case 0x0E:
		return "SRIMM"
	case 0x0F:
		return "FB-DIMM"
	case 0x10:
		return "Die"
	}
	return fmt.Sprintf("unknown(0x%02X)", f)
}

// discoverMemoryModules appends one device per populated DIMM. Devices are added
// directly (not via addDevice) so the aggregate inventory.memory capability is
// not duplicated per module; inventory.memory.modules is registered explicitly.
func (p *Provider) discoverMemoryModules() {
	table, err := readSMBIOSTable()
	if err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.memory.modules", Status: domain.StatusUnavailable, Reason: err.Error()})
		return
	}
	dimms := parseSMBIOSMemory(table)
	if len(dimms) == 0 {
		p.caps = append(p.caps, domain.Capability{ID: "inventory.memory.modules", Status: domain.StatusUnavailable, Reason: "no populated SMBIOS type-17 memory devices"})
		return
	}
	for i, d := range dimms {
		props := map[string]string{
			"sizeBytes":  fmt.Sprintf("%d", d.SizeBytes),
			"formFactor": d.FormFactor,
			"type":       d.Type,
		}
		if d.SpeedMTs > 0 {
			props["speedMTs"] = fmt.Sprintf("%d", d.SpeedMTs)
		}
		if d.ConfiguredMTs > 0 {
			props["configuredMTs"] = fmt.Sprintf("%d", d.ConfiguredMTs)
		}
		if d.Manufacturer != "" {
			props["manufacturer"] = d.Manufacturer
		}
		if d.PartNumber != "" {
			props["partNumber"] = d.PartNumber
		}
		if d.Serial != "" {
			props["serial"] = d.Serial // report layer redacts key "serial"
		}
		if d.BankLocator != "" {
			props["bankLocator"] = d.BankLocator
		}
		name := strings.TrimSpace(d.Locator + " " + d.BankLocator)
		if name == "" {
			name = fmt.Sprintf("DIMM %d", i)
		}
		p.devices = append(p.devices, domain.Device{ID: fmt.Sprintf("win:dimm:%d", i), Category: "memory", DisplayName: name, Properties: props})
	}
	p.caps = append(p.caps, domain.Capability{ID: "inventory.memory.modules", Status: domain.StatusOK})
}
