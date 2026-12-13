//go:build windows

// Package lhm mirrors the read-only sensor snapshot that an already-running
// LibreHardwareMonitor process publishes on its own WMI namespace. KitsuneHW
// never installs, starts or drives LibreHardwareMonitor: a missing namespace
// simply yields an unavailable capability.
package lhm

import (
	"errors"
	"runtime"
	"strconv"
	"time"

	ole "github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

const (
	moniker       = `winmgmts:{impersonationLevel=impersonate}!\\.\root\LibreHardwareMonitor`
	sensorQuery   = `SELECT Identifier,Name,Value,Parent FROM Sensor`
	hardwareQuery = `SELECT Identifier,Name FROM Hardware`
)

var errTimeout = errors.New("WMI query timed out")

// sensorRow is one LibreHardwareMonitor Sensor instance, reduced to the
// properties this provider maps. Parent is the parent hardware identifier, not a
// display name: LibreHardwareMonitor's Hardware class holds the names.
type sensorRow struct {
	Identifier string
	Name       string
	Parent     string
	Value      float64
}

// query runs one WMI read on its own locked OS thread and bounds the wait. A
// hung COM call cannot be cancelled, so the goroutine is abandoned and the
// caller gets errTimeout; the provider stops polling on that error.
func query(q string, each func(*ole.IDispatch), timeout time.Duration) error {
	ch := make(chan error, 1)
	go func() {
		ch <- execQuery(q, each)
	}()
	select {
	case err := <-ch:
		return err
	case <-time.After(timeout):
		return errTimeout
	}
}

func execQuery(q string, each func(*ole.IDispatch)) error {
	// COM apartments are per-thread: pin this goroutine before initializing.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err == nil {
		defer ole.CoUninitialize()
	}
	unk, err := ole.GetObject(moniker, nil, nil)
	if err != nil {
		return err
	}
	defer unk.Release()
	disp, err := unk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer disp.Release()

	res, err := oleutil.CallMethod(disp, "ExecQuery", q)
	if err != nil {
		return err
	}
	defer res.Clear()
	set := res.ToIDispatch()
	if set == nil {
		return errors.New("ExecQuery returned no result set")
	}
	return oleutil.ForEach(set, func(v *ole.VARIANT) error {
		defer v.Clear() // releases the SWbemObject reference held by this item
		if obj := v.ToIDispatch(); obj != nil {
			each(obj)
		}
		return nil
	})
}

// readSensors returns every Sensor instance. LibreHardwareMonitor coerces a
// missing reading to 0 before publishing it, so a zero here can mean "no data".
func readSensors(timeout time.Duration) ([]sensorRow, error) {
	var rows []sensorRow
	err := query(sensorQuery, func(obj *ole.IDispatch) {
		value, ok := propFloat(obj, "Value")
		if !ok {
			return
		}
		rows = append(rows, sensorRow{
			Identifier: propString(obj, "Identifier"),
			Name:       propString(obj, "Name"),
			Parent:     propString(obj, "Parent"),
			Value:      value,
		})
	}, timeout)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// readHardwareNames maps hardware identifier -> display name. Only discovery
// needs it, so it is not part of every poll.
func readHardwareNames(timeout time.Duration) (map[string]string, error) {
	names := map[string]string{}
	err := query(hardwareQuery, func(obj *ole.IDispatch) {
		if id := propString(obj, "Identifier"); id != "" {
			names[id] = propString(obj, "Name")
		}
	}, timeout)
	if err != nil {
		return nil, err
	}
	return names, nil
}

func propString(obj *ole.IDispatch, name string) string {
	v, err := oleutil.GetProperty(obj, name)
	if err != nil {
		return ""
	}
	defer v.Clear()
	if v.VT != ole.VT_BSTR {
		return ""
	}
	return v.ToString()
}

// propFloat accepts WMI real32 (LibreHardwareMonitor's Value/Min/Max type) and
// the integer/string variants older builds emit.
func propFloat(obj *ole.IDispatch, name string) (float64, bool) {
	v, err := oleutil.GetProperty(obj, name)
	if err != nil {
		return 0, false
	}
	defer v.Clear()
	switch val := v.Value().(type) {
	case float32:
		return float64(val), true
	case float64:
		return val, true
	case int32:
		return float64(val), true
	case int64:
		return float64(val), true
	case string:
		f, err := strconv.ParseFloat(val, 64)
		if err != nil {
			return 0, false
		}
		return f, true
	}
	return 0, false
}
