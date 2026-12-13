//go:build windows

package windows

import (
	"encoding/binary"
	"testing"
)

func TestParseStorageDeviceDescriptor(t *testing.T) {
	buf := make([]byte, 64)
	binary.LittleEndian.PutUint32(buf[4:], uint32(len(buf)))
	buf[10] = 1
	binary.LittleEndian.PutUint32(buf[12:], 36)
	binary.LittleEndian.PutUint32(buf[16:], 43)
	copy(buf[36:], "ACME\x00")
	copy(buf[43:], "Disk\x00")
	d, err := parseStorageDeviceDescriptor(buf)
	if err != nil || d.Vendor != "ACME" || d.Product != "Disk" || !d.Removable {
		t.Fatalf("descriptor=%+v err=%v", d, err)
	}
}

func TestParseStorageTemperatureComposite(t *testing.T) {
	buf := make([]byte, 40)
	binary.LittleEndian.PutUint32(buf[4:], uint32(len(buf)))
	binary.LittleEndian.PutUint16(buf[12:], 1)
	binary.LittleEndian.PutUint16(buf[24:], 0)
	binary.LittleEndian.PutUint16(buf[26:], 42)
	temp, err := parseStorageTemperature(buf)
	if err != nil || temp.Celsius != 42 || temp.Index != 0 {
		t.Fatalf("temp=%+v err=%v", temp, err)
	}
}

func TestParseStorageTemperatureRejectsShortInfo(t *testing.T) {
	buf := make([]byte, tempDescHeader)
	binary.LittleEndian.PutUint16(buf[12:], 1)
	if _, err := parseStorageTemperature(buf); err == nil {
		t.Fatal("short temperature descriptor accepted")
	}
}

func TestParseSmartDataStableIDs(t *testing.T) {
	buf := make([]byte, smartReadBufferSize)
	// Attribute 5 at the first slot, ID 0x09 second, unknown 0xAA third, then a
	// zero-ID terminator so nothing after it is read.
	putSmartAttr(buf[2:], 5, 0x00, 0x05)
	putSmartAttr(buf[2+smartAttrEntrySize:], 9, 0x00, 0x64)   // power-on hours raw = 100
	putSmartAttr(buf[2+2*smartAttrEntrySize:], 0xAA, 0x00, 3) // not stable, ignored
	buf[2+3*smartAttrEntrySize] = 0                           // terminator

	attrs := parseSmartData(buf)
	if len(attrs) != 2 {
		t.Fatalf("got %d attrs, want 2: %+v", len(attrs), attrs)
	}
	if attrs[5].Raw != 5 {
		t.Fatalf("attr 5 raw=%d", attrs[5].Raw)
	}
	if a, ok := attrs[9]; !ok || a.Raw != 100 || a.Current != 0x64 {
		t.Fatalf("attr 9=%+v ok=%v", a, ok)
	}
	if _, ok := attrs[0xAA]; ok {
		t.Fatal("unsolicited attribute 0xAA kept")
	}
}

func putSmartAttr(e []byte, id, worst, raw byte) {
	e = e[:smartAttrEntrySize]
	e[0] = id  // ID
	e[3] = raw // CurrentValue
	e[4] = worst
	e[5] = raw // RawData low byte
}

func TestParseSmartDataRejectsShortBuffer(t *testing.T) {
	if attrs := parseSmartData(make([]byte, 100)); len(attrs) != 0 {
		t.Fatalf("short buffer parsed: %+v", attrs)
	}
}
