//go:build darwin

package darwin

import (
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// sysctlString reads a documented sysctl node as a NUL-trimmed string.
func sysctlString(name string) (string, error) {
	return unix.Sysctl(name)
}

// sysctlUint reads an integer sysctl node. macOS returns either 4 or 8 bytes
// depending on the node, so the width is taken from the payload.
func sysctlUint(name string) (uint64, error) {
	raw, err := unix.SysctlRaw(name)
	if err != nil {
		return 0, err
	}
	return parseSysctlUint(raw)
}

func parseSysctlUint(raw []byte) (uint64, error) {
	switch len(raw) {
	case 4:
		return uint64(binary.LittleEndian.Uint32(raw)), nil
	case 8:
		return binary.LittleEndian.Uint64(raw), nil
	}
	return 0, fmt.Errorf("unexpected sysctl integer size %d", len(raw))
}

// cpuTicks is the aggregate kern.cp_time array: user, nice, sys, intr, idle.
type cpuTicks struct {
	User, Nice, Sys, Intr, Idle uint64
}

func (c cpuTicks) busy() uint64  { return c.User + c.Nice + c.Sys + c.Intr }
func (c cpuTicks) total() uint64 { return c.busy() + c.Idle }

// errCPTimeAbsent marks the node as missing or useless on this kernel: recent
// Apple Silicon releases keep the sysctl but return all zeros.
var errCPTimeAbsent = errors.New("kern.cp_time not provided by this kernel")

// readCPTime reads the aggregate CPU tick counters. Elements are uint64 on
// 64-bit macOS and uint32 in the legacy layout; order is fixed by the kernel
// (CP_USER, CP_NICE, CP_SYS, CP_INTR, CP_IDLE).
func readCPTime() (cpuTicks, error) {
	raw, err := unix.SysctlRaw("kern.cp_time")
	if err != nil {
		return cpuTicks{}, err
	}
	ticks, err := parseCPTime(raw)
	if err != nil {
		return cpuTicks{}, err
	}
	if ticks.total() == 0 {
		return cpuTicks{}, errCPTimeAbsent
	}
	return ticks, nil
}

func parseCPTime(raw []byte) (cpuTicks, error) {
	const states = 5
	if len(raw) == 0 || len(raw)%states != 0 {
		return cpuTicks{}, fmt.Errorf("unexpected kern.cp_time size %d", len(raw))
	}
	values := make([]uint64, states)
	switch width := len(raw) / states; width {
	case 4:
		for i := range values {
			values[i] = uint64(binary.LittleEndian.Uint32(raw[i*4:]))
		}
	case 8:
		for i := range values {
			values[i] = binary.LittleEndian.Uint64(raw[i*8:])
		}
	default:
		return cpuTicks{}, fmt.Errorf("unexpected kern.cp_time element size %d", width)
	}
	return cpuTicks{User: values[0], Nice: values[1], Sys: values[2], Intr: values[3], Idle: values[4]}, nil
}

// loadPercent turns two aggregate tick snapshots into busy CPU percentage.
// ok is false when the counters did not advance (reset or wrap).
func loadPercent(prev, cur cpuTicks) (float64, bool) {
	if cur.total() < prev.total() {
		return 0, false
	}
	dTotal := cur.total() - prev.total()
	if dTotal == 0 {
		return 0, false
	}
	dBusy := cur.busy() - prev.busy()
	if cur.busy() < prev.busy() {
		return 0, false
	}
	return float64(dBusy) / float64(dTotal) * 100, true
}

type memInfo struct {
	TotalBytes     uint64
	AvailableBytes uint64
}

// readMemory combines documented vm sysctls. Page counts are not exposed as a
// single "available" counter, so free + inactive + speculative is used, the same
// reclaimable pool Activity Monitor reports as available. Older kernels may lack
// the speculative node, so partial reads are accepted.
func readMemory() (memInfo, error) {
	total, err := sysctlUint("hw.memsize")
	if err != nil {
		return memInfo{}, err
	}
	pageSize := uint64(unix.Getpagesize())
	if pageSize == 0 {
		return memInfo{}, fmt.Errorf("unexpected page size 0")
	}
	var pages uint64
	var lastErr error
	read := 0
	for _, name := range []string{"vm.page_free_count", "vm.page_inactive_count", "vm.page_speculative_count"} {
		v, err := sysctlUint(name)
		if err != nil {
			lastErr = err
			continue
		}
		pages += v
		read++
	}
	if read == 0 {
		return memInfo{}, lastErr
	}
	avail := pages * pageSize
	if avail > total {
		avail = total
	}
	return memInfo{TotalBytes: total, AvailableBytes: avail}, nil
}

// usedPercent derives memory load from page counts. The guard is required: the
// bytes are uint64, so an available figure above total would wrap huge.
func usedPercent(m memInfo) float64 {
	if m.TotalBytes == 0 || m.AvailableBytes >= m.TotalBytes {
		return 0
	}
	used := float64(m.TotalBytes-m.AvailableBytes) / float64(m.TotalBytes) * 100
	if used > 100 {
		return 100
	}
	return used
}

// uptimeSeconds derives uptime from kern.boottime (a struct timeval), avoiding
// any private API for boot time.
func uptimeSeconds(now time.Time) (uint64, error) {
	tv, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return 0, err
	}
	boot := time.Unix(tv.Sec, int64(tv.Usec)*int64(time.Microsecond))
	if boot.IsZero() || boot.After(now) {
		return 0, fmt.Errorf("kern.boottime out of range")
	}
	return uint64(now.Sub(boot).Seconds()), nil
}
