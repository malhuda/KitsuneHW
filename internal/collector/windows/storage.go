//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"kitsunehw/internal/domain"
)

// Documented, unprivileged storage probes: IOCTL_STORAGE_QUERY_PROPERTY,
// IOCTL_STORAGE_GET_DEVICE_NUMBER, IOCTL_STORAGE_PREDICT_FAILURE and
// IOCTL_DISK_GET_LENGTH_INFO. No pass-through, no SMART attribute pages, no
// admin requirement assumed: access denied becomes a capability, not silence.
const (
	ioctlDiskGetLengthInfo      = 0x0007405C // CTL_CODE(IOCTL_DISK_BASE, 0x0017, METHOD_BUFFERED, FILE_READ_ACCESS)
	ioctlStorageGetDeviceNumber = 0x002D1080 // CTL_CODE(IOCTL_STORAGE_BASE, 0x0420, METHOD_BUFFERED, FILE_ANY_ACCESS)
	ioctlStoragePredictFailure  = 0x002D1100 // CTL_CODE(IOCTL_STORAGE_BASE, 0x0440, METHOD_BUFFERED, FILE_ANY_ACCESS)
	ioctlStorageQueryProperty   = 0x002D1400 // CTL_CODE(IOCTL_STORAGE_BASE, 0x0500, METHOD_BUFFERED, FILE_ANY_ACCESS)

	storageDeviceProperty            = 0
	storageDeviceSeekPenaltyProperty = 7
	storageDeviceTemperatureProperty = 26

	deviceDescHeader = 36
	seekPenaltySize  = 12
	tempDescHeader   = 24 // Version+Size+Critical+Warning+InfoCount+Reserved0[2]+Reserved1[2]
	tempInfoSize     = 16
	notReportedTemp  = int16(-0x8000) // STORAGE_TEMPERATURE_VALUE_NOT_REPORTED

	fileShareRead  = 0x00000001
	fileShareWrite = 0x00000002
	openExisting   = 3

	maxPhysicalDrives = 32

	// IOCTL_DISK_PERFORMANCE: CTL_CODE(IOCTL_DISK_BASE, 0x0008, METHOD_BUFFERED,
	// FILE_ANY_ACCESS). DISK_PERFORMANCE is 88 bytes on x64 (LARGE_INTEGERs padded
	// to 8-byte alignment).
	ioctlDiskPerformance = 0x00070020
	diskPerformanceSize  = 88
	// SMART immediate IOCTLs on \\.\PhysicalDriveN via DeviceIoControl.
	ioctlSmartGetVersion = 0x0007C080
	ioctlSmartReadData   = 0x0007C088
	smartReadBufferSize  = 512
	smartGetVersionSize  = 24 // GETVERSIONINPARAMS: 4 bytes + 5 DWORDs
	// ATA SMART data page (ata_smart_values): 2-byte RevisionNumber, then 30
	// vendor attribute entries of 12 bytes each. An entry with ID 0 ends the list.
	smartAttrOffset    = 2
	smartAttrEntrySize = 12
	smartAttrCount     = 30
)

var (
	procCreateFileW     = kernel32.NewProc("CreateFileW")
	procDeviceIoControl = kernel32.NewProc("DeviceIoControl")
	errShortDescriptor  = errors.New("storage descriptor too short")
	errNoTemperature    = errors.New("no temperature info block")
)

// storageDevice is one physical drive kept for sampling.
type storageDevice struct {
	path       string
	devID      string
	hasTemp    bool
	perfOK     bool // handle opened for throughput + SMART attempts
	smartOK    bool // SMART attribute table readable on this drive
	perfPrev   *diskCounters
	perfPrevAt time.Time
	smartIDs   []byte // stable SMART IDs this drive actually returned
}

// storageDescriptor is the fixed STORAGE_DEVICE_DESCRIPTOR plus strings.
type storageDescriptor struct {
	Vendor    string
	Product   string
	Revision  string
	Serial    string
	BusType   uint32
	Removable bool
}

// storageTempInfo is one STORAGE_TEMPERATURE_INFO block, Celsius signed.
type storageTempInfo struct {
	Index     uint16
	Celsius   int16
	Over      int16
	Under     int16
	Critical  int16
	Warning   int16
	InfoCount int
}

func openDevice(path string) (syscall.Handle, error) {
	return openDeviceAccess(path, 0) // zero access: query-only handle, no read/write
}

func openDeviceAccess(path string, access uint32) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	r, _, callErr := procCreateFileW.Call(
		uintptr(unsafe.Pointer(p)), uintptr(access),
		fileShareRead|fileShareWrite, 0, openExisting, 0, 0,
	)
	h := syscall.Handle(r)
	if h == syscall.InvalidHandle {
		return syscall.InvalidHandle, errnoOr(callErr)
	}
	return h, nil
}

func deviceIoControl(h syscall.Handle, code uint32, in, out []byte) (uint32, error) {
	var inPtr, outPtr uintptr
	if len(in) > 0 {
		inPtr = uintptr(unsafe.Pointer(&in[0]))
	}
	if len(out) > 0 {
		outPtr = uintptr(unsafe.Pointer(&out[0]))
	}
	var returned uint32
	r, _, callErr := procDeviceIoControl.Call(
		uintptr(h), uintptr(code), inPtr, uintptr(len(in)),
		outPtr, uintptr(len(out)), uintptr(unsafe.Pointer(&returned)), 0,
	)
	if r == 0 {
		return 0, errnoOr(callErr)
	}
	return returned, nil
}

func errnoOr(e error) error {
	if errno, ok := e.(syscall.Errno); ok && errno != 0 {
		return errno
	}
	return errors.New("native call failed")
}

func isAccessDenied(err error) bool {
	return errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}

func isNotFound(err error) bool {
	return errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) ||
		errors.Is(err, syscall.ERROR_PATH_NOT_FOUND)
}

// parseStorageDeviceDescriptor decodes the fixed header and its NUL-terminated
// UTF-8 string offsets. Offsets are validated against the reported Size.
func parseStorageDeviceDescriptor(buf []byte) (storageDescriptor, error) {
	var d storageDescriptor
	if len(buf) < deviceDescHeader {
		return d, errShortDescriptor
	}
	size := binary.LittleEndian.Uint32(buf[4:])
	if size == 0 || int(size) > len(buf) {
		size = uint32(len(buf))
	}
	if size < deviceDescHeader {
		return d, errShortDescriptor
	}
	d.Removable = buf[10] != 0
	d.BusType = binary.LittleEndian.Uint32(buf[28:])
	str := func(off uint32) string {
		if off == 0 || int(off) >= int(size) {
			return ""
		}
		rest := buf[off:size]
		if i := bytes.IndexByte(rest, 0); i >= 0 {
			rest = rest[:i]
		}
		return strings.TrimSpace(string(rest))
	}
	d.Vendor = str(binary.LittleEndian.Uint32(buf[12:]))
	d.Product = str(binary.LittleEndian.Uint32(buf[16:]))
	d.Revision = str(binary.LittleEndian.Uint32(buf[20:]))
	d.Serial = str(binary.LittleEndian.Uint32(buf[24:]))
	return d, nil
}

// parseStorageTemperature decodes STORAGE_TEMPERATURE_DATA_DESCRIPTOR. Index 0
// is the composite value; otherwise the first block is used.
func parseStorageTemperature(buf []byte) (storageTempInfo, error) {
	if len(buf) < tempDescHeader {
		return storageTempInfo{}, errShortDescriptor
	}
	size := binary.LittleEndian.Uint32(buf[4:])
	if size == 0 || int(size) > len(buf) {
		size = uint32(len(buf))
	}
	count := int(binary.LittleEndian.Uint16(buf[12:]))
	if count == 0 {
		return storageTempInfo{}, errNoTemperature
	}
	if need := tempDescHeader + count*tempInfoSize; int(size) < need {
		count = (int(size) - tempDescHeader) / tempInfoSize
		if count <= 0 {
			return storageTempInfo{}, errShortDescriptor
		}
	}
	out := storageTempInfo{
		Critical:  int16(binary.LittleEndian.Uint16(buf[8:])),
		Warning:   int16(binary.LittleEndian.Uint16(buf[10:])),
		InfoCount: count,
	}
	picked := false
	for i := 0; i < count; i++ {
		b := buf[tempDescHeader+i*tempInfoSize:]
		info := storageTempInfo{
			Index:   binary.LittleEndian.Uint16(b[0:]),
			Celsius: int16(binary.LittleEndian.Uint16(b[2:])),
			Over:    int16(binary.LittleEndian.Uint16(b[4:])),
			Under:   int16(binary.LittleEndian.Uint16(b[6:])),
		}
		if !picked || info.Index == 0 {
			out.Index, out.Celsius, out.Over, out.Under = info.Index, info.Celsius, info.Over, info.Under
			picked = true
		}
		if info.Index == 0 {
			break
		}
	}
	return out, nil
}

// parseSeekPenalty decodes DEVICE_SEEK_PENALTY_DESCRIPTOR.IncursSeekPenalty.
func parseSeekPenalty(buf []byte) (bool, error) {
	if len(buf) < seekPenaltySize {
		return false, errShortDescriptor
	}
	return buf[8] != 0, nil
}

// parsePredictFailure decodes STORAGE_PREDICT_FAILURE.PredictFailure.
func parsePredictFailure(buf []byte) (bool, bool) {
	if len(buf) < 4 {
		return false, false
	}
	return binary.LittleEndian.Uint32(buf[0:]) != 0, true
}

// diskCounters is the byte-count snapshot from DISK_PERFORMANCE used for deltas.
type diskCounters struct {
	BytesRead    int64
	BytesWritten int64
}

// parseDiskPerformance reads the two LARGE_INTEGER counters at the start of
// DISK_PERFORMANCE (BytesRead[0:8], BytesWritten[8:16]).
func parseDiskPerformance(buf []byte) (diskCounters, error) {
	if len(buf) < 16 {
		return diskCounters{}, errShortDescriptor
	}
	return diskCounters{
		BytesRead:    int64(binary.LittleEndian.Uint64(buf[0:])),
		BytesWritten: int64(binary.LittleEndian.Uint64(buf[8:])),
	}, nil
}

// smartAttribute is one parsed SMART vendor attribute (ID + raw 6-byte value).
type smartAttribute struct {
	ID      byte
	Current byte
	Worst   byte
	Raw     uint64
}

var stableSmartIDs = []byte{5, 9, 12, 190, 194, 197, 198, 199}

// parseSmartData walks the 512-byte SMART_READ_DATA block. Layout: 2-byte
// RevisionNumber + DriveNumber[2], then up to 30 vendor attribute entries of 12
// bytes (ID, flags[2], current, worst, raw[6], reserved). An entry with ID 0
// terminates the list. Only the stable IDs are kept. Bounds are checked.
func parseSmartData(buf []byte) map[byte]smartAttribute {
	out := map[byte]smartAttribute{}
	if len(buf) < smartReadBufferSize {
		return out
	}
	want := map[byte]bool{}
	for _, id := range stableSmartIDs {
		want[id] = true
	}
	for i := 0; i < smartAttrCount; i++ {
		off := smartAttrOffset + i*smartAttrEntrySize
		if off+smartAttrEntrySize > smartReadBufferSize {
			break
		}
		e := buf[off : off+smartAttrEntrySize]
		id := e[0]
		if id == 0 {
			break
		}
		if !want[id] {
			continue
		}
		raw := uint64(e[5]) | uint64(e[6])<<8 | uint64(e[7])<<16 |
			uint64(e[8])<<24 | uint64(e[9])<<32 | uint64(e[10])<<40
		out[id] = smartAttribute{ID: id, Current: e[3], Worst: e[4], Raw: raw}
	}
	return out
}

func busTypeName(t uint32) string {
	switch t {
	case 1:
		return "SCSI"
	case 2:
		return "ATAPI"
	case 3:
		return "ATA"
	case 4:
		return "IEEE1394"
	case 5:
		return "SSA"
	case 6:
		return "Fibre"
	case 7:
		return "USB"
	case 8:
		return "RAID"
	case 9:
		return "iSCSI"
	case 10:
		return "SAS"
	case 11:
		return "SATA"
	case 12:
		return "SD"
	case 13:
		return "MMC"
	case 14:
		return "Virtual"
	case 15:
		return "FileBackedVirtual"
	case 16:
		return "StorageSpaces"
	case 17:
		return "NVMe"
	case 18:
		return "SCM"
	case 19:
		return "UFS"
	}
	return fmt.Sprintf("unknown(%d)", t)
}

// volumeDiskMap maps physical disk numbers to logical drives on them.
func volumeDiskMap() map[uint32][]string {
	out := map[uint32][]string{}
	drives, err := logicalDrives()
	if err != nil {
		return out
	}
	for _, d := range drives {
		root := d
		if !strings.HasSuffix(root, `\`) {
			root += `\`
		}
		h, err := openDevice(root)
		if err != nil {
			continue
		}
		var num [12]byte
		if _, err := deviceIoControl(h, ioctlStorageGetDeviceNumber, nil, num[:]); err == nil {
			out[binary.LittleEndian.Uint32(num[4:])] = append(out[binary.LittleEndian.Uint32(num[4:])], d)
		}
		syscall.CloseHandle(h)
	}
	return out
}

func (p *Provider) discoverStorage() {
	volumes := volumeDiskMap()
	tempOK, predictOK, denied := 0, 0, 0
	perfOK, smartOK, smartAttempted := 0, 0, 0
	seen := 0
	for i := uint32(0); i < maxPhysicalDrives; i++ {
		path := fmt.Sprintf(`\\.\PhysicalDrive%d`, i)
		h, err := openDevice(path)
		if err != nil {
			if isNotFound(err) {
				continue // sparse disk numbering; keep probing the bounded range
			}
			if isAccessDenied(err) {
				denied++
			}
			continue
		}
		query := make([]byte, 12)
		binary.LittleEndian.PutUint32(query[0:], storageDeviceProperty)
		out := make([]byte, 4096)
		if _, err := deviceIoControl(h, ioctlStorageQueryProperty, query, out); err != nil {
			if isAccessDenied(err) {
				denied++
			}
			syscall.CloseHandle(h)
			continue
		}
		desc, err := parseStorageDeviceDescriptor(out)
		if err != nil || (desc.Vendor == "" && desc.Product == "") {
			syscall.CloseHandle(h)
			continue // pseudo/filter disk with no identity
		}

		devID := fmt.Sprintf("win:storage:%d", i)
		sd := storageDevice{path: path, devID: devID}
		props := map[string]string{"index": fmt.Sprintf("%d", i), "busType": busTypeName(desc.BusType)}
		if desc.Vendor != "" {
			props["vendor"] = desc.Vendor
		}
		if desc.Product != "" {
			props["product"] = desc.Product
		}
		if desc.Revision != "" {
			props["revision"] = desc.Revision
		}
		if desc.Serial != "" {
			props["serial"] = desc.Serial
		}
		if desc.Removable {
			props["removable"] = "true"
		}
		if letters := volumes[i]; len(letters) > 0 {
			props["volumes"] = strings.Join(letters, ",")
		}
		lenBuf := make([]byte, 8)
		if _, err := deviceIoControl(h, ioctlDiskGetLengthInfo, nil, lenBuf); err == nil {
			if n := binary.LittleEndian.Uint64(lenBuf); n > 0 {
				props["sizeBytes"] = fmt.Sprintf("%d", n)
			}
		}

		seekBuf := make([]byte, seekPenaltySize)
		binary.LittleEndian.PutUint32(seekBuf[0:], storageDeviceSeekPenaltyProperty)
		if _, err := deviceIoControl(h, ioctlStorageQueryProperty, seekBuf[:12], seekBuf); err == nil {
			if rotational, err := parseSeekPenalty(seekBuf); err == nil {
				props["rotational"] = fmt.Sprintf("%t", rotational)
			}
		}

		predict := make([]byte, 516)
		if _, err := deviceIoControl(h, ioctlStoragePredictFailure, nil, predict); err == nil {
			if failing, ok := parsePredictFailure(predict); ok {
				predictOK++
				props["predictFailure"] = fmt.Sprintf("%t", failing)
			}
		}

		tempBuf := make([]byte, 256)
		binary.LittleEndian.PutUint32(tempBuf[0:], storageDeviceTemperatureProperty)
		if _, err := deviceIoControl(h, ioctlStorageQueryProperty, tempBuf[:12], tempBuf); err == nil {
			if temp, err := parseStorageTemperature(tempBuf); err == nil && temp.Celsius != notReportedTemp {
				sd.hasTemp = true
				tempOK++
				props["temperatureC"] = fmt.Sprintf("%d", temp.Celsius)
				if temp.Critical > 0 {
					props["criticalTemperatureC"] = fmt.Sprintf("%d", temp.Critical)
				}
			}
		}
		syscall.CloseHandle(h)

		// Throughput and SMART need a read handle; the descriptor handle above is
		// access-free. Failure is a capability reason, never a fabricated zero.
		if ph, err := openDeviceAccess(path, 0x80000000 /*GENERIC_READ*/); err == nil {
			smartAttempted++
			if perf, err := readDiskPerformance(ph); err == nil {
				sd.perfOK = true
				perfOK++
				sd.perfPrev = &perf
				sd.perfPrevAt = time.Now()
			}
			if smartErr := smartSupported(ph); smartErr == nil {
				if attrs, err := readSmartData(ph); err == nil && len(attrs) > 0 {
					sd.smartOK = true
					smartOK++
					for _, id := range stableSmartIDs {
						if _, ok := attrs[id]; ok {
							sd.smartIDs = append(sd.smartIDs, id)
						}
					}
				}
			}
			syscall.CloseHandle(ph)
		} else if isAccessDenied(err) {
			denied++
		}

		seen++
		p.storages = append(p.storages, sd)
		name := strings.TrimSpace(desc.Vendor + " " + desc.Product)
		if name == "" {
			name = fmt.Sprintf("Physical drive %d", i)
		}
		p.addDevice(domain.Device{ID: devID, Category: "storagePhysical", DisplayName: name, Properties: props})
		p.addSensor(domain.Sensor{
			ID: devID + "/temp.composite", DeviceID: devID, MetricKey: "temp", Channel: "composite",
			Name: "Temperature " + name, Unit: "C", Source: "IOCTL_STORAGE_QUERY_PROPERTY",
		})
		if sd.perfOK {
			p.addSensor(domain.Sensor{
				ID: devID + "/read.bytes_per_sec", DeviceID: devID, MetricKey: "read", Channel: "bytes_per_sec",
				Name: "Read Throughput " + name, Unit: "B/s", Source: "IOCTL_DISK_PERFORMANCE",
			})
			p.addSensor(domain.Sensor{
				ID: devID + "/write.bytes_per_sec", DeviceID: devID, MetricKey: "write", Channel: "bytes_per_sec",
				Name: "Write Throughput " + name, Unit: "B/s", Source: "IOCTL_DISK_PERFORMANCE",
			})
		}
		for _, id := range sd.smartIDs {
			p.addSensor(domain.Sensor{
				ID:        fmt.Sprintf("%s/smart.%d", devID, id),
				DeviceID:  devID,
				MetricKey: "smart",
				Channel:   fmt.Sprintf("%d", id),
				Name:      fmt.Sprintf("SMART %d %s", id, smartIDName(id)),
				Unit:      "raw",
				Source:    "IOCTL_SMART_READ_DATA",
			})
		}
	}

	if seen == 0 {
		if denied > 0 {
			p.caps = append(p.caps, domain.Capability{ID: "inventory.storagePhysical", Status: domain.StatusPermissionDenied, Reason: "physical drive handles denied to standard user"})
		} else {
			p.caps = append(p.caps, domain.Capability{ID: "inventory.storagePhysical", Status: domain.StatusUnavailable, Reason: "no physical drive answered the descriptor query"})
		}
	}
	if tempOK > 0 {
		p.caps = append(p.caps, domain.Capability{ID: "storage.temperature", Status: domain.StatusOK})
	} else {
		p.caps = append(p.caps, domain.Capability{ID: "storage.temperature", Status: domain.StatusUnsupported, Reason: "no drive reports STORAGE_TEMPERATURE_DATA_DESCRIPTOR"})
	}
	if predictOK > 0 {
		p.caps = append(p.caps, domain.Capability{ID: "storage.reliability", Status: domain.StatusOK, Reason: "IOCTL_STORAGE_PREDICT_FAILURE only; SMART attribute pages need pass-through"})
	} else {
		p.caps = append(p.caps, domain.Capability{ID: "storage.reliability", Status: domain.StatusUnavailable, Reason: "IOCTL_STORAGE_PREDICT_FAILURE not answered"})
	}
	if perfOK > 0 {
		p.caps = append(p.caps, domain.Capability{ID: "storage.throughput", Status: domain.StatusOK})
	} else {
		p.caps = append(p.caps, domain.Capability{ID: "storage.throughput", Status: domain.StatusUnsupported, Reason: "no physical drive could be opened with GENERIC_READ"})
	}
	switch {
	case smartOK > 0:
		p.caps = append(p.caps, domain.Capability{ID: "storage.smart.attributes", Status: domain.StatusOK})
	case smartAttempted > 0:
		p.caps = append(p.caps, domain.Capability{ID: "storage.smart.attributes", Status: domain.StatusUnsupported, Reason: "SMART requires administrator privileges"})
	default:
		p.caps = append(p.caps, domain.Capability{ID: "storage.smart.attributes", Status: domain.StatusUnsupported, Reason: "no physical drive handle available for SMART"})
	}
}

// sampleStorage reads the composite temperature and adds per-drive throughput
// and SMART sensors. One pass per poll: no background loop, no subprocess.
func (p *Provider) sampleStorage(emit func(string, string, string, *float64, domain.Status, string)) {
	for i := range p.storages {
		sd := &p.storages[i]
		p.sampleStorageTemp(sd, emit)
		p.sampleStorageThroughput(sd, emit)
		p.sampleStorageSMART(sd, emit)
	}
}

func (p *Provider) sampleStorageTemp(sd *storageDevice, emit func(string, string, string, *float64, domain.Status, string)) {
	id := sd.devID + "/temp.composite"
	if !sd.hasTemp {
		emit(id, "C", "IOCTL_STORAGE_QUERY_PROPERTY", nil, domain.StatusUnsupported, "drive did not report temperature at discovery")
		return
	}
	h, err := openDevice(sd.path)
	if err != nil {
		emit(id, "C", "IOCTL_STORAGE_QUERY_PROPERTY", nil, domain.StatusUnavailable, err.Error())
		return
	}
	buf := make([]byte, 256)
	binary.LittleEndian.PutUint32(buf[0:], storageDeviceTemperatureProperty)
	_, err = deviceIoControl(h, ioctlStorageQueryProperty, buf[:12], buf)
	syscall.CloseHandle(h)
	if err != nil {
		emit(id, "C", "IOCTL_STORAGE_QUERY_PROPERTY", nil, domain.StatusUnavailable, err.Error())
		return
	}
	temp, err := parseStorageTemperature(buf)
	if err != nil || temp.Celsius == notReportedTemp {
		emit(id, "C", "IOCTL_STORAGE_QUERY_PROPERTY", nil, domain.StatusUnavailable, err.Error())
		return
	}
	v := float64(temp.Celsius)
	emit(id, "C", "IOCTL_STORAGE_QUERY_PROPERTY", &v, domain.StatusOK, "")
}

// sampleStorageThroughput opens the drive with GENERIC_READ and computes
// bytes/sec from the published DISK_PERFORMANCE counters. First sample has no
// baseline, so it reports unavailable, never zero.
func (p *Provider) sampleStorageThroughput(sd *storageDevice, emit func(string, string, string, *float64, domain.Status, string)) {
	if !sd.perfOK {
		return // no handle at discovery: no sensors declared, nothing to emit
	}
	readID := sd.devID + "/read.bytes_per_sec"
	writeID := sd.devID + "/write.bytes_per_sec"
	h, err := openDeviceAccess(sd.path, 0x80000000 /*GENERIC_READ*/)
	if err != nil {
		emit(readID, "B/s", "IOCTL_DISK_PERFORMANCE", nil, domain.StatusUnavailable, err.Error())
		emit(writeID, "B/s", "IOCTL_DISK_PERFORMANCE", nil, domain.StatusUnavailable, err.Error())
		return
	}
	cur, err := readDiskPerformance(h)
	syscall.CloseHandle(h)
	if err != nil {
		emit(readID, "B/s", "IOCTL_DISK_PERFORMANCE", nil, domain.StatusUnavailable, err.Error())
		emit(writeID, "B/s", "IOCTL_DISK_PERFORMANCE", nil, domain.StatusUnavailable, err.Error())
		return
	}
	now := time.Now()
	prev := sd.perfPrev
	prevAt := sd.perfPrevAt
	sd.perfPrev = &cur
	sd.perfPrevAt = now
	if prev == nil || prevAt.IsZero() {
		emit(readID, "B/s", "IOCTL_DISK_PERFORMANCE", nil, domain.StatusUnavailable, "baseline pending")
		emit(writeID, "B/s", "IOCTL_DISK_PERFORMANCE", nil, domain.StatusUnavailable, "baseline pending")
		return
	}
	secs := now.Sub(prevAt).Seconds()
	if secs <= 0 {
		emit(readID, "B/s", "IOCTL_DISK_PERFORMANCE", nil, domain.StatusUnavailable, "baseline pending")
		emit(writeID, "B/s", "IOCTL_DISK_PERFORMANCE", nil, domain.StatusUnavailable, "baseline pending")
		return
	}
	readBps := float64(cur.BytesRead-prev.BytesRead) / secs
	writeBps := float64(cur.BytesWritten-prev.BytesWritten) / secs
	if readBps < 0 {
		readBps = 0 // counter reset (e.g. system resume); do not report a negative rate
	}
	if writeBps < 0 {
		writeBps = 0
	}
	emit(readID, "B/s", "IOCTL_DISK_PERFORMANCE", &readBps, domain.StatusOK, "")
	emit(writeID, "B/s", "IOCTL_DISK_PERFORMANCE", &writeBps, domain.StatusOK, "")
}

// readDiskPerformance issues IOCTL_DISK_PERFORMANCE and parses the counters.
func readDiskPerformance(h syscall.Handle) (diskCounters, error) {
	buf := make([]byte, diskPerformanceSize)
	if _, err := deviceIoControl(h, ioctlDiskPerformance, nil, buf); err != nil {
		return diskCounters{}, err
	}
	return parseDiskPerformance(buf)
}

// smartSupported probes IOCTL_SMART_GET_VERSION on a read handle. Any failure
// means attribute pages are not attempted; the error carries the reason (usually
// access denied for a standard user).
func smartSupported(h syscall.Handle) error {
	buf := make([]byte, smartGetVersionSize) // GETVERSIONINPARAMS
	_, err := deviceIoControl(h, ioctlSmartGetVersion, nil, buf)
	return err
}

// readSmartData issues IOCTL_SMART_READ_DATA and parses the stable attribute IDs.
func readSmartData(h syscall.Handle) (map[byte]smartAttribute, error) {
	buf := make([]byte, smartReadBufferSize)
	if _, err := deviceIoControl(h, ioctlSmartReadData, nil, buf); err != nil {
		return nil, err
	}
	return parseSmartData(buf), nil
}

func smartIDName(id byte) string {
	switch id {
	case 5:
		return "Reallocated Sectors"
	case 9:
		return "Power-On Hours"
	case 12:
		return "Power Cycles"
	case 190:
		return "Airflow Temperature"
	case 194:
		return "Temperature"
	case 197:
		return "Pending Sectors"
	case 198:
		return "Uncorrectable Sectors"
	case 199:
		return "CRC Errors"
	}
	return "Attribute"
}

func (p *Provider) sampleStorageSMART(sd *storageDevice, emit func(string, string, string, *float64, domain.Status, string)) {
	if !sd.smartOK || len(sd.smartIDs) == 0 {
		return // no attributes were readable at discovery: no sensors declared
	}
	h, err := openDeviceAccess(sd.path, 0x80000000 /*GENERIC_READ*/)
	if err != nil {
		for _, id := range sd.smartIDs {
			emit(fmt.Sprintf("%s/smart.%d", sd.devID, id), "raw", "IOCTL_SMART_READ_DATA", nil, domain.StatusUnavailable, err.Error())
		}
		return
	}
	attrs, err := readSmartData(h)
	syscall.CloseHandle(h)
	for _, id := range sd.smartIDs {
		sensorID := fmt.Sprintf("%s/smart.%d", sd.devID, id)
		if err != nil {
			emit(sensorID, "raw", "IOCTL_SMART_READ_DATA", nil, domain.StatusUnavailable, err.Error())
			continue
		}
		a, ok := attrs[id]
		if !ok {
			emit(sensorID, "raw", "IOCTL_SMART_READ_DATA", nil, domain.StatusUnavailable, "attribute not present in SMART block")
			continue
		}
		v := float64(a.Raw)
		emit(sensorID, "raw", "IOCTL_SMART_READ_DATA", &v, domain.StatusOK, "")
	}
}
