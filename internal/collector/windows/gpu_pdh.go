//go:build windows

package windows

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"kitsunehw/internal/domain"
)

// GPU utilisation and dedicated VRAM come from the documented Performance Data
// Helper (PDH) counter sets "GPU Engine" and "GPU Adapter Memory": the same
// counters Task Manager reads. Unprivileged, no vendor SDK, no kernel driver,
// no COM.
//
// PDH instances carry an adapter LUID, which changes every boot and therefore
// cannot be a sensor identity. DXGI (gpu_dxgi.go) maps LUID -> PCI IDs; that is
// joined to the display registry inventory, and sensors hang off the stable
// device ID win:gpu:<n>.
//
// Only utilisation and dedicated VRAM exist in these counter sets. Temperature,
// clocks, fan speed and board power are absent and stay unsupported.

const (
	gpuEngineCounterPath = `\GPU Engine(*)\Utilization Percentage`
	gpuMemoryCounterPath = `\GPU Adapter Memory(*)\Dedicated Usage`

	pdhFmtDouble = 0x00000200

	pdhMoreData = 0x800007D2
	pdhNoData   = 0x800007D6
)

var (
	pdh                       = syscall.NewLazyDLL("pdh.dll")
	procPdhOpenQueryW         = pdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounterW = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData   = pdh.NewProc("PdhCollectQueryData")
	procPdhGetFormattedArray  = pdh.NewProc("PdhGetFormattedCounterArrayW")
	procPdhCloseQuery         = pdh.NewProc("PdhCloseQuery")
	procPdhEnumObjectItemsW   = pdh.NewProc("PdhEnumObjectItemsW")
)

// pdhFmtItem mirrors PDH_FMT_COUNTERVALUE_ITEM_W (24 bytes on amd64: name
// pointer, CStatus+padding, then the 8-byte value union).
type pdhFmtItem struct {
	Name    *uint16
	CStatus uint32
	_       uint32
	Value   float64
}

// gpuQuery owns one PDH query with the engine and memory wildcards.
type gpuQuery struct {
	handle     uintptr
	engine     uintptr
	memory     uintptr
	haveMemory bool
}

func (q *gpuQuery) Close() {
	if q != nil && q.handle != 0 {
		procPdhCloseQuery.Call(q.handle)
		q.handle = 0
	}
}

func pdhErr(op string, status uintptr) error {
	if status == 0 {
		return nil
	}
	return fmt.Errorf("%s status 0x%x", op, uint32(status))
}

func callPdh(proc *syscall.LazyProc, args ...uintptr) uintptr {
	r, _, _ := proc.Call(args...)
	return r
}

func openGPUQuery() (*gpuQuery, error) {
	q := &gpuQuery{}
	if err := pdhErr("PdhOpenQuery", callPdh(procPdhOpenQueryW, 0, 0, uintptr(unsafe.Pointer(&q.handle)))); err != nil {
		return nil, err
	}
	engine, err := addEnglishCounter(q.handle, gpuEngineCounterPath)
	if err != nil {
		q.Close()
		return nil, err
	}
	q.engine = engine
	// Adapter memory exists on Win10+; absence only drops the VRAM sensors.
	if memory, err := addEnglishCounter(q.handle, gpuMemoryCounterPath); err == nil {
		q.memory = memory
		q.haveMemory = true
	}
	if err := q.collect(); err != nil {
		q.Close()
		return nil, err
	}
	return q, nil
}

func addEnglishCounter(query uintptr, path string) (uintptr, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var handle uintptr
	if err := pdhErr("PdhAddEnglishCounter", callPdh(procPdhAddEnglishCounterW, query, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&handle)))); err != nil {
		return 0, err
	}
	return handle, nil
}

// collect advances the counters. Rate counters need two collects before their
// value is valid, so the discovery-time collect becomes the first baseline.
func (q *gpuQuery) collect() error {
	return pdhErr("PdhCollectQueryData", callPdh(procPdhCollectQueryData, q.handle))
}

// values reads a wildcard counter as (instance name, value) pairs.
func (q *gpuQuery) values(counter uintptr) ([]pdhFmtItem, error) {
	var size, count uint32
	status := callPdh(procPdhGetFormattedArray, counter, pdhFmtDouble,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), 0)
	if uint32(status) == pdhNoData {
		return nil, nil
	}
	if uint32(status) != pdhMoreData {
		if err := pdhErr("PdhGetFormattedCounterArray(size)", status); err != nil {
			return nil, err
		}
		if count == 0 {
			return nil, nil
		}
	}
	if size == 0 || count == 0 {
		return nil, nil
	}
	buf := make([]byte, size)
	var got uint32
	if err := pdhErr("PdhGetFormattedCounterArray", callPdh(procPdhGetFormattedArray, counter, pdhFmtDouble,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&got)), uintptr(unsafe.Pointer(&buf[0])))); err != nil {
		return nil, err
	}
	stride := int(unsafe.Sizeof(pdhFmtItem{}))
	n := int(got)
	if n <= 0 || n*stride > len(buf) {
		n = len(buf) / stride
	}
	items := unsafe.Slice((*pdhFmtItem)(unsafe.Pointer(&buf[0])), n)
	out := make([]pdhFmtItem, 0, n)
	for _, it := range items {
		if it.Name != nil {
			out = append(out, it)
		}
	}
	return out, nil
}

func utf16At(p *uint16) string {
	if p == nil {
		return ""
	}
	var n int
	for ptr := unsafe.Pointer(p); *(*uint16)(unsafe.Add(ptr, n*2)) != 0; n++ {
		if n > 512 {
			return ""
		}
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

// gpuEngineInstance is a decoded "\GPU Engine" instance.
type gpuEngineInstance struct {
	luid   uint64
	phys   uint32
	engine string // normalized engine type, e.g. "3d", "video decode"
}

// parseEngineInstance decodes
// pid_<pid>_luid_0x<high>_0x<low>_phys_<n>_eng_<n>_engtype_<name>.
// The engine type may contain spaces; it is the tail.
func parseEngineInstance(name string) (gpuEngineInstance, bool) {
	var out gpuEngineInstance
	parts := strings.Split(name, "_")
	haveLuid, havePhys := false, false
	for i := 0; i < len(parts); i++ {
		switch parts[i] {
		case "luid":
			if i+2 >= len(parts) {
				return out, false
			}
			hi, err1 := parseHex32(parts[i+1])
			lo, err2 := parseHex32(parts[i+2])
			if err1 != nil || err2 != nil {
				return out, false
			}
			out.luid = hi<<32 | lo
			haveLuid = true
			i += 2
		case "phys":
			if i+1 >= len(parts) {
				return out, false
			}
			v, err := strconv.ParseUint(parts[i+1], 10, 32)
			if err != nil {
				return out, false
			}
			out.phys = uint32(v)
			havePhys = true
			i++
		case "engtype":
			out.engine = normalizeEngineType(strings.Join(parts[i+1:], " "))
			return out, haveLuid && havePhys && out.engine != ""
		case "pid", "eng":
			i++
		}
	}
	return out, false
}

func parseHex32(s string) (uint64, error) {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "0x"), "0X")
	return strconv.ParseUint(s, 16, 32)
}

type gpuMemoryInstance struct {
	luid uint64
	phys uint32
}

// parseMemoryInstance decodes luid_0x<high>_0x<low>_phys_<n>.
func parseMemoryInstance(name string) (gpuMemoryInstance, bool) {
	var out gpuMemoryInstance
	parts := strings.Split(name, "_")
	haveLuid, havePhys := false, false
	for i := 0; i < len(parts); i++ {
		switch parts[i] {
		case "luid":
			if i+2 >= len(parts) {
				return out, false
			}
			hi, err1 := parseHex32(parts[i+1])
			lo, err2 := parseHex32(parts[i+2])
			if err1 != nil || err2 != nil {
				return out, false
			}
			out.luid = hi<<32 | lo
			haveLuid = true
			i += 2
		case "phys":
			if i+1 >= len(parts) {
				return out, false
			}
			v, err := strconv.ParseUint(parts[i+1], 10, 32)
			if err != nil {
				return out, false
			}
			out.phys = uint32(v)
			havePhys = true
			i++
		}
	}
	return out, haveLuid && havePhys
}

// normalizeEngineType drops the per-instance index suffix ("video decode 1" ->
// "video decode") so engine types are stable channel names.
func normalizeEngineType(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if i := strings.LastIndexByte(raw, ' '); i > 0 {
		if _, err := strconv.ParseUint(raw[i+1:], 10, 32); err == nil {
			raw = strings.TrimSpace(raw[:i])
		}
	}
	return raw
}

func engineChannel(engine string) string {
	return strings.ReplaceAll(strings.ToLower(engine), " ", "-")
}

// pdhUtilSample is one decoded utilisation instance with a valid value.
type pdhUtilSample struct {
	luid   uint64
	engine string
	value  float64
}

// aggregateGPUUtilization turns PDH instances into per-adapter, per-engine
// values. Processes sharing one engine serialise on it, so their percentages
// add (capped at 100). The adapter total is the busiest engine, because engines
// run in parallel and a sum would exceed 100%.
func aggregateGPUUtilization(items []pdhUtilSample) (map[uint64]map[string]float64, map[uint64]float64) {
	byEngine := map[uint64]map[string]float64{}
	for _, it := range items {
		if it.engine == "" {
			continue
		}
		m := byEngine[it.luid]
		if m == nil {
			m = map[string]float64{}
			byEngine[it.luid] = m
		}
		m[it.engine] += it.value
	}
	total := make(map[uint64]float64, len(byEngine))
	for luid, engines := range byEngine {
		var busiest float64
		for engine, v := range engines {
			if v > 100 {
				v = 100
			}
			if v < 0 {
				v = 0
			}
			engines[engine] = v
			if v > busiest {
				busiest = v
			}
		}
		total[luid] = busiest
	}
	return byEngine, total
}

// pciIDs is the PCI identity parsed from a display class MatchingDeviceId.
type pciIDs struct {
	vendorID uint32
	deviceID uint32
	subSysID uint32
	revision uint32
}

// parseMatchingDeviceID reads PCI\VEN_1002&DEV_1636&SUBSYS_508217AA&REV_D3.
// Missing fields stay zero and simply do not take part in matching.
func parseMatchingDeviceID(id string) (pciIDs, bool) {
	var out pciIDs
	if !strings.HasPrefix(strings.ToUpper(id), `PCI\`) {
		return out, false
	}
	fields := strings.Split(id[4:], "&")
	haveVendor, haveDevice := false, false
	for _, f := range fields {
		eq := strings.IndexByte(f, '_')
		if eq <= 0 {
			continue
		}
		key := strings.ToUpper(f[:eq])
		val := f[eq+1:]
		switch key {
		case "VEN":
			if v, err := strconv.ParseUint(val, 16, 32); err == nil {
				out.vendorID, haveVendor = uint32(v), true
			}
		case "DEV":
			if v, err := strconv.ParseUint(val, 16, 32); err == nil {
				out.deviceID, haveDevice = uint32(v), true
			}
		case "SUBSYS":
			if v, err := strconv.ParseUint(val, 16, 32); err == nil {
				out.subSysID = uint32(v)
			}
		case "REV":
			if v, err := strconv.ParseUint(val, 16, 32); err == nil {
				out.revision = uint32(v)
			}
		}
	}
	return out, haveVendor && haveDevice
}

// gpuPDHAdapter links one inventory device to its runtime LUID.
type gpuPDHAdapter struct {
	devID   string
	luid    uint64
	vram    uint64
	engines []string
}

// matchAdapters pairs DXGI adapters with inventory devices by PCI identity.
// A VEN/DEV match must be unique; when two adapters share it, SUBSYS and REV
// break the tie. An unresolved pair is dropped, never guessed.
func matchAdapters(adapters []gpuAdapter, dxgiAdapters []dxgiAdapter) map[string]dxgiAdapter {
	type key struct{ ven, dev uint32 }
	byKey := map[key][]dxgiAdapter{}
	for _, d := range dxgiAdapters {
		k := key{d.desc.VendorID, d.desc.DeviceID}
		byKey[k] = append(byKey[k], d)
	}
	out := map[string]dxgiAdapter{}
	for i, a := range adapters {
		ids, ok := parseMatchingDeviceID(a.props["pnpId"])
		if !ok {
			continue
		}
		cands := byKey[key{ids.vendorID, ids.deviceID}]
		if len(cands) == 1 {
			out[fmt.Sprintf("win:gpu:%d", i)] = cands[0]
			continue
		}
		for _, c := range cands {
			// A zero SUBSYS cannot distinguish identical models; refuse to guess.
			if ids.subSysID != 0 && c.desc.SubSysID == ids.subSysID && (ids.revision == 0 || c.desc.Revision == ids.revision) {
				out[fmt.Sprintf("win:gpu:%d", i)] = c
				break
			}
		}
	}
	return out
}

// discoverGPUMetrics declares utilisation and VRAM sensors for the inventory
// adapters whose LUID was resolved through DXGI.
func (p *Provider) discoverGPUMetrics(adapters []gpuAdapter) {
	dxgiAdapters, err := enumerateDXGIAdapters()
	if err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "gpu.sensors", Status: domain.StatusUnavailable,
			Reason: "adapter LUID enumeration failed: " + err.Error()})
		return
	}
	matched := matchAdapters(adapters, dxgiAdapters)
	if len(matched) == 0 {
		p.caps = append(p.caps, domain.Capability{ID: "gpu.sensors", Status: domain.StatusUnavailable,
			Reason: "DXGI adapters did not map to the display-driver registry inventory"})
		return
	}

	query, err := openGPUQuery()
	if err != nil {
		p.caps = append(p.caps, domain.Capability{ID: "gpu.sensors", Status: domain.StatusError,
			Reason: "PDH GPU query: " + err.Error()})
		return
	}
	p.gpuQuery = query

	// Engine types come from the live instance list; PDH wildcard counters
	// report their instance names only after a second collect, so take it here.
	enginesByLuid := map[uint64]map[string]bool{}
	if err := query.collect(); err == nil {
		if items, err := query.values(query.engine); err == nil {
			for _, it := range items {
				inst, ok := parseEngineInstance(utf16At(it.Name))
				if !ok {
					continue
				}
				if enginesByLuid[inst.luid] == nil {
					enginesByLuid[inst.luid] = map[string]bool{}
				}
				enginesByLuid[inst.luid][inst.engine] = true
			}
		}
	}
	if len(enginesByLuid) == 0 {
		p.caps = append(p.caps, domain.Capability{ID: "gpu.sensors", Status: domain.StatusUnavailable,
			Reason: "PDH GPU Engine exposed no instances"})
		return
	}

	for devID, d := range matched {
		vram, _ := parseUint(matchedVRAM(adapters, devID))
		a := gpuPDHAdapter{devID: devID, luid: d.luid, vram: vram}
		for engine := range enginesByLuid[d.luid] {
			a.engines = append(a.engines, engine)
		}
		sort.Strings(a.engines)
		p.gpuAdapters = append(p.gpuAdapters, a)
	}
	sort.Slice(p.gpuAdapters, func(i, j int) bool { return p.gpuAdapters[i].devID < p.gpuAdapters[j].devID })

	for _, a := range p.gpuAdapters {
		total := domain.Sensor{ID: a.devID + "/utilization.total", DeviceID: a.devID, MetricKey: "utilization", Channel: "total", Name: "GPU Utilization Total", Unit: "%", Source: "PDH GPU Engine"}
		p.addSensor(total)
		for _, engine := range a.engines {
			p.addSensor(domain.Sensor{
				ID: a.devID + "/utilization." + engineChannel(engine), DeviceID: a.devID,
				MetricKey: "utilization", Channel: engineChannel(engine),
				Name: "GPU " + engine + " Utilization", Unit: "%", Source: "PDH GPU Engine",
			})
		}
		if a.vram > 0 {
			p.addSensor(domain.Sensor{ID: a.devID + "/vram.used.bytes", DeviceID: a.devID, MetricKey: "vram", Channel: "used.bytes", Name: "GPU Dedicated VRAM Used", Unit: "B", Source: "PDH GPU Adapter Memory"})
			p.addSensor(domain.Sensor{ID: a.devID + "/vram.used.percent", DeviceID: a.devID, MetricKey: "vram", Channel: "used.percent", Name: "GPU Dedicated VRAM Used", Unit: "%", Source: "PDH GPU Adapter Memory"})
		}
	}
	p.caps = append(p.caps, domain.Capability{ID: "gpu.sensors", Status: domain.StatusOK,
		Reason: "PDH GPU Engine utilisation and dedicated VRAM; no temperature, clock, fan or power counters exist in this API"})
}

func matchedVRAM(adapters []gpuAdapter, devID string) string {
	for i, a := range adapters {
		if fmt.Sprintf("win:gpu:%d", i) == devID {
			return a.props["vramBytes"]
		}
	}
	return ""
}

func parseUint(s string) (uint64, bool) {
	v, err := strconv.ParseUint(s, 10, 64)
	return v, err == nil
}

// sampleGPU reads one PDH snapshot and emits the declared sensors. The first
// collect happens at discovery, so values are valid from the first Sample.
func (p *Provider) sampleGPU(emit func(string, string, string, *float64, domain.Status, string)) {
	if p.gpuQuery == nil {
		return
	}
	covered := map[uint64]bool{}
	for _, a := range p.gpuAdapters {
		covered[a.luid] = true
	}
	err := p.gpuQuery.collect()
	byEngine := map[uint64]map[string]float64{}
	total := map[uint64]float64{}
	haveUtil := false
	reason := "no GPU engine instance reported data"
	status := domain.StatusUnavailable
	if err != nil {
		status = domain.StatusError
		reason = "PDH collect: " + err.Error()
	} else if items, verr := p.gpuQuery.values(p.gpuQuery.engine); verr != nil {
		status = domain.StatusError
		reason = "PDH GPU Engine: " + verr.Error()
	} else {
		var samples []pdhUtilSample
		for _, it := range items {
			if it.CStatus != 0 { // PDH_INVALID_DATA on an instance created this poll
				continue
			}
			inst, ok := parseEngineInstance(utf16At(it.Name))
			if !ok || !covered[inst.luid] {
				continue
			}
			samples = append(samples, pdhUtilSample{luid: inst.luid, engine: inst.engine, value: it.Value})
		}
		byEngine, total = aggregateGPUUtilization(samples)
		haveUtil = len(samples) > 0
	}

	vram := map[uint64]float64{}
	vramErr := error(nil)
	if err == nil && p.gpuQuery.haveMemory {
		if items, merr := p.gpuQuery.values(p.gpuQuery.memory); merr != nil {
			vramErr = merr
		} else {
			for _, it := range items {
				if it.CStatus != 0 {
					continue
				}
				inst, ok := parseMemoryInstance(utf16At(it.Name))
				if !ok || inst.phys != 0 || !covered[inst.luid] {
					continue // phys!=0 is the non-local (sysmem) segment
				}
				vram[inst.luid] = it.Value
			}
		}
	}

	for _, a := range p.gpuAdapters {
		if v, ok := total[a.luid]; ok && haveUtil {
			emit(a.devID+"/utilization.total", "%", "PDH GPU Engine", domain.Float(v), domain.StatusOK, "")
		} else {
			emit(a.devID+"/utilization.total", "%", "PDH GPU Engine", nil, status, reason)
		}
		for _, engine := range a.engines {
			sensorID := a.devID + "/utilization." + engineChannel(engine)
			if v, ok := byEngine[a.luid][engine]; ok && haveUtil {
				emit(sensorID, "%", "PDH GPU Engine", domain.Float(v), domain.StatusOK, "")
			} else {
				emit(sensorID, "%", "PDH GPU Engine", nil, status, reason)
			}
		}
		if a.vram == 0 {
			continue
		}
		if v, ok := vram[a.luid]; ok && vramErr == nil {
			emit(a.devID+"/vram.used.bytes", "B", "PDH GPU Adapter Memory", domain.Float(v), domain.StatusOK, "")
			emit(a.devID+"/vram.used.percent", "%", "PDH GPU Adapter Memory", domain.Float(v/float64(a.vram)*100), domain.StatusOK, "")
		} else {
			vramReason := "no dedicated usage instance"
			vramStatus := domain.StatusUnavailable
			if vramErr != nil {
				vramStatus = domain.StatusError
				vramReason = "PDH GPU Adapter Memory: " + vramErr.Error()
			}
			emit(a.devID+"/vram.used.bytes", "B", "PDH GPU Adapter Memory", nil, vramStatus, vramReason)
			emit(a.devID+"/vram.used.percent", "%", "PDH GPU Adapter Memory", nil, vramStatus, vramReason)
		}
	}
}
