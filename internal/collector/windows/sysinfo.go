//go:build windows

package windows

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx    = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetLogicalDriveStringsW = kernel32.NewProc("GetLogicalDriveStringsW")
	procGetDiskFreeSpaceExW     = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetDriveTypeW           = kernel32.NewProc("GetDriveTypeW")
	procGetVolumeInformationW   = kernel32.NewProc("GetVolumeInformationW")
	procGetTickCount64          = kernel32.NewProc("GetTickCount64")

	ntdll                        = syscall.NewLazyDLL("ntdll.dll")
	procNtQuerySystemInformation = ntdll.NewProc("NtQuerySystemInformation")
	procRtlGetVersion            = ntdll.NewProc("RtlGetVersion")

	iphlpapi       = syscall.NewLazyDLL("iphlpapi.dll")
	procGetIfTable = iphlpapi.NewProc("GetIfTable")

	powrprof = syscall.NewLazyDLL("powrprof.dll")
)

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func memoryStatus() (memoryStatusEx, bool) {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	return m, r != 0
}

// cpuTimes mirrors SYSTEM_PROCESSOR_PERFORMANCE_INFORMATION (48 bytes).
type cpuTimes struct {
	Idle, Kernel, User, Dpc, Interrupt int64
}

func queryProcessorTimes() ([]cpuTimes, error) {
	n := runtime.NumCPU()
	if n == 0 {
		n = 1
	}
	buf := make([]byte, n*48)
	var returned uint32
	status, _, _ := procNtQuerySystemInformation.Call(8, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&returned)))
	if status != 0 {
		return nil, fmt.Errorf("NtQuerySystemInformation status 0x%x", status)
	}
	count := int(returned) / 48
	out := make([]cpuTimes, count)
	for i := 0; i < count; i++ {
		b := buf[i*48:]
		out[i] = cpuTimes{
			Idle:      int64(binary.LittleEndian.Uint64(b[0:])),
			Kernel:    int64(binary.LittleEndian.Uint64(b[8:])),
			User:      int64(binary.LittleEndian.Uint64(b[16:])),
			Dpc:       int64(binary.LittleEndian.Uint64(b[24:])),
			Interrupt: int64(binary.LittleEndian.Uint64(b[32:])),
		}
	}
	return out, nil
}

// sampleCPU returns load readings keyed by sensor ID. First call has no
// baseline, so it emits unavailable instead of a fake zero.
func (p *Provider) sampleCPU() (map[string]float64, error) {
	cur, err := queryProcessorTimes()
	if err != nil {
		return nil, err
	}
	out := map[string]float64{}
	if len(p.cpuPrev) != len(cur) {
		p.cpuPrev = cur
		return out, nil // baseline pending, not an error
	}
	var totalDelta, totalIdle float64
	for i, c := range cur {
		pv := p.cpuPrev[i]
		dTotal := float64((c.Kernel - pv.Kernel) + (c.User - pv.User))
		dIdle := float64(c.Idle - pv.Idle)
		if dTotal <= 0 {
			continue
		}
		load := (1 - dIdle/dTotal) * 100
		if load < 0 {
			load = 0
		}
		if load > 100 {
			load = 100
		}
		out[fmt.Sprintf("win:cpu:0/load.core%d", i)] = load
		totalDelta += dTotal
		totalIdle += dIdle
	}
	p.cpuPrev = cur
	if totalDelta > 0 {
		out["win:cpu:0/load.total"] = (1 - totalIdle/totalDelta) * 100
	}
	return out, nil
}

func uptimeSeconds() (uint64, bool) {
	r, _, _ := procGetTickCount64.Call()
	if r == 0 {
		return 0, false
	}
	return uint64(r) / 1000, true
}

type osVersionInfoEx struct {
	OSVersionInfoSize uint32
	MajorVersion      uint32
	MinorVersion      uint32
	BuildNumber       uint32
	PlatformID        uint32
	CSDVersion        [128]uint16
}

func osVersion() (uint32, uint32, uint32, bool) {
	var v osVersionInfoEx
	v.OSVersionInfoSize = uint32(unsafe.Sizeof(v))
	r, _, _ := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&v)))
	if r != 0 {
		return 0, 0, 0, false
	}
	return v.MajorVersion, v.MinorVersion, v.BuildNumber, true
}

func logicalDrives() ([]string, error) {
	n, _, err := procGetLogicalDriveStringsW.Call(0, 0)
	if n == 0 {
		return nil, errors.New("GetLogicalDriveStringsW failed: " + err.Error())
	}
	buf := make([]uint16, n+1)
	r, _, err := procGetLogicalDriveStringsW.Call(uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])))
	if r == 0 {
		return nil, errors.New("GetLogicalDriveStringsW failed: " + err.Error())
	}
	var drives []string
	start := 0
	for i, c := range buf {
		if c == 0 {
			if i == start {
				break
			}
			d := syscall.UTF16ToString(buf[start:i])
			drives = append(drives, d)
			start = i + 1
		}
	}
	return drives, nil
}

func volumeInfo(root string) (label, fs string, ok bool) {
	rootPtr, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return "", "", false
	}
	// Skip removable drives that are empty: they report failure and would only
	// add noise.
	driveType, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(rootPtr)))
	if driveType == 1 { // DRIVE_NO_ROOT_DIR
		return "", "", false
	}
	labelBuf := make([]uint16, 256)
	fsBuf := make([]uint16, 256)
	var serial, maxComponent, flags uint32
	r, _, _ := procGetVolumeInformationW.Call(
		uintptr(unsafe.Pointer(rootPtr)),
		uintptr(unsafe.Pointer(&labelBuf[0])), uintptr(len(labelBuf)),
		uintptr(unsafe.Pointer(&serial)), uintptr(unsafe.Pointer(&maxComponent)), uintptr(unsafe.Pointer(&flags)),
		uintptr(unsafe.Pointer(&fsBuf[0])), uintptr(len(fsBuf)),
	)
	if r == 0 {
		return "", "", false
	}
	return syscall.UTF16ToString(labelBuf), syscall.UTF16ToString(fsBuf), true
}

func diskFree(root string) (available, total, free uint64, err error) {
	rootPtr, convErr := syscall.UTF16PtrFromString(root)
	if convErr != nil {
		return 0, 0, 0, convErr
	}
	r, _, callErr := procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(rootPtr)),
		uintptr(unsafe.Pointer(&available)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&free)),
	)
	if r == 0 {
		return 0, 0, 0, callErr
	}
	return available, total, free, nil
}

const mibIfRowSize = 860

type netRow struct {
	Index       uint32
	Type        uint32
	MTU         uint32
	InOctets    uint32
	OutOctets   uint32
	OperStatus  uint32
	DescrLen    uint32
	Description string
	MAC         string
}

// ifTable reads GetIfTable rows at fixed offsets. Layout is stable since
// Windows 2000; 32-bit byte counters wrap, handled by domain.Counter32.
func ifTable() ([]netRow, error) {
	var size uint32
	r, _, _ := procGetIfTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if r == 0 || size == 0 {
		return nil, errors.New("GetIfTable size query failed")
	}
	buf := make([]byte, size)
	size = uint32(len(buf)) // pdwSize is in/out: must carry the real buffer size
	r, _, err := procGetIfTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if r != 0 {
		return nil, errors.New("GetIfTable failed: " + err.Error())
	}
	// GetIfTable returns MIB_IFTABLE: 4-byte dwNumEntries header, then fixed
	// 860-byte rows (MIB_IFROW). The header must be skipped.
	if len(buf) < 4 {
		return nil, errors.New("GetIfTable returned short buffer")
	}
	count := int(binary.LittleEndian.Uint32(buf[0:4]))
	if count < 0 || 4+count*mibIfRowSize > len(buf) {
		count = (len(buf) - 4) / mibIfRowSize
	}
	rows := make([]netRow, 0, count)
	for i := 0; i < count; i++ {
		b := buf[4+i*mibIfRowSize:]
		name := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), 256))
		descrLen := binary.LittleEndian.Uint32(b[600:])
		descr := ""
		if descrLen > 0 && int(descrLen) <= 256 {
			// MIB_IFROW strings are fixed-width and NUL padded.
			descr = strings.TrimRight(string(b[604:604+descrLen]), "\x00")
		}
		_ = name
		rows = append(rows, netRow{
			Index:       binary.LittleEndian.Uint32(b[512:]),
			Type:        binary.LittleEndian.Uint32(b[516:]),
			MTU:         binary.LittleEndian.Uint32(b[520:]),
			OperStatus:  binary.LittleEndian.Uint32(b[544:]),
			InOctets:    binary.LittleEndian.Uint32(b[552:]),
			OutOctets:   binary.LittleEndian.Uint32(b[576:]),
			DescrLen:    descrLen,
			Description: descr,
			MAC:         formatMAC(b[532:540], binary.LittleEndian.Uint32(b[528:])),
		})
	}
	return rows, nil
}

func formatMAC(b []byte, length uint32) string {
	if length == 0 || length > 8 {
		return ""
	}
	parts := make([]string, length)
	for i := uint32(0); i < length; i++ {
		parts[i] = fmt.Sprintf("%02X", b[i])
	}
	return joinColon(parts)
}

func joinColon(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ":"
		}
		out += p
	}
	return out
}
