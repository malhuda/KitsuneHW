//go:build linux

package linux

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// cpuTimes aggregates the fields of one /proc/stat "cpu" line. total includes
// steal and guest time so the busy ratio stays sane inside VMs.
type cpuTimes struct {
	idle  uint64
	total uint64
}

// parseCPUStat reads the aggregate line and each per-core line. Line lengths
// vary across kernel versions, so it handles 4 to 10 numeric fields.
func parseCPUStat(data string) (cpuTimes, []cpuTimes, error) {
	var agg cpuTimes
	var cores []cpuTimes
	seenAgg := false
	for _, line := range strings.Split(data, "\n") {
		if !strings.HasPrefix(line, "cpu") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		nums := make([]uint64, 0, len(fields)-1)
		for _, f := range fields[1:] {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				nums = nil
				break
			}
			nums = append(nums, v)
		}
		if len(nums) < 4 {
			continue
		}
		var total, idle uint64
		// Fields: user nice system idle iowait irq softirq steal. guest and
		// guest_nice are already included in user and nice, so summing them
		// twice would inflate the total.
		for i, v := range nums {
			if i >= 8 {
				break
			}
			total += v
		}
		// user nice system idle iowait irq softirq steal ...
		idle = nums[3]
		if len(nums) > 4 {
			idle += nums[4]
		}
		t := cpuTimes{idle: idle, total: total}
		if fields[0] == "cpu" {
			agg, seenAgg = t, true
			continue
		}
		if _, err := strconv.Atoi(strings.TrimPrefix(fields[0], "cpu")); err == nil {
			cores = append(cores, t)
		}
	}
	if !seenAgg {
		return cpuTimes{}, nil, errors.New("no aggregate cpu line in /proc/stat")
	}
	return agg, cores, nil
}

// parseMemInfo returns the requested keys in kibibytes, as /proc/meminfo reports
// them. Missing keys stay zero; callers treat MemTotal == 0 as unreadable.
func parseMemInfo(data string) map[string]uint64 {
	out := map[string]uint64{}
	for _, line := range strings.Split(data, "\n") {
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		if v, err := strconv.ParseUint(fields[0], 10, 64); err == nil {
			out[key] = v
		}
	}
	return out
}

// parseUptime returns the first field of /proc/uptime in seconds.
func parseUptime(data string) (float64, bool) {
	fields := strings.Fields(data)
	if len(fields) == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func parseUint(s string) (uint64, error) {
	return strconv.ParseUint(strings.TrimSpace(s), 10, 64)
}

// parseNumber accepts the integer or decimal form used by sysfs attributes and
// rejects NaN/Inf so a malformed file cannot poison statistics.
func parseNumber(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// sanitize makes an interface or device name safe inside a stable sensor ID.
func sanitize(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}
