//go:build windows

package windows

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Thin, read-only DXGI enumeration. CreateDXGIFactory1 and
// IDXGIAdapter1::GetDesc1 are documented; no vendor SDK, no driver, no COM
// registration. Used only to learn which adapter LUID belongs to which PCI
// device, because PDH GPU Engine instances are keyed by LUID.
//
// DXGI keeps working when QueryDisplayConfig does not (no interactive display
// attached to the calling session), which is why the LUID join uses DXGI.

var (
	dxgi                   = syscall.NewLazyDLL("dxgi.dll")
	procCreateDXGIFactory1 = dxgi.NewProc("CreateDXGIFactory1")
)

var iidIDXGIFactory1 = guid{
	Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba,
	Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87},
}

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// dxgiAdapterDesc mirrors DXGI_ADAPTER_DESC1 (x64: 128 wchars, 4 uint32,
// 3 SIZE_T, LUID).
type dxgiAdapterDesc struct {
	Description           [128]uint16
	VendorID              uint32
	DeviceID              uint32
	SubSysID              uint32
	Revision              uint32
	DedicatedVideoMemory  uintptr
	DedicatedSystemMemory uintptr
	SharedSystemMemory    uintptr
	Luid                  luidPair
	Flags                 uint32
}

// dxgiAdapter is one enumerated adapter and its LUID.
type dxgiAdapter struct {
	desc dxgiAdapterDesc
	luid uint64
	name string
}

// vtableMethod calls interface method at slot idx. COM method slots are fixed
// by the published IDXGIFactory1 / IDXGIAdapter1 declarations.
func vtableMethod(iface unsafe.Pointer, idx int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(iface)
	fn := *(*uintptr)(unsafe.Add(vtbl, idx*int(unsafe.Sizeof(uintptr(0)))))
	full := append([]uintptr{uintptr(iface)}, args...)
	r, _, _ := syscall.SyscallN(fn, full...)
	return r
}

// IDXGIFactory1 slots: 0-2 IUnknown, 3-6 IDXGIObject (SetPrivateData,
// SetPrivateDataInterface, GetPrivateData, GetParent), 7 EnumAdapters,
// 8-11 factory methods, 12 EnumAdapters1.
const idxgiFactoryEnumAdapters1 = 12

// IDXGIAdapter1 slots: 0-6 as above, 7 EnumOutputs, 8 GetDesc, 9
// CheckInterfaceSupport, 10 GetDesc1.
const idxgiAdapterGetDesc1 = 10

func enumerateDXGIAdapters() ([]dxgiAdapter, error) {
	var factory unsafe.Pointer
	if r, _, _ := procCreateDXGIFactory1.Call(
		uintptr(unsafe.Pointer(&iidIDXGIFactory1)),
		uintptr(unsafe.Pointer(&factory)),
	); r != 0 {
		return nil, fmt.Errorf("CreateDXGIFactory1 HRESULT 0x%x", uint32(r))
	}
	if factory == nil {
		return nil, fmt.Errorf("CreateDXGIFactory1 returned a nil factory")
	}
	defer vtableMethod(factory, 2) // IUnknown::Release

	var out []dxgiAdapter
	for i := uintptr(0); i < 16; i++ {
		var adapter unsafe.Pointer
		r := vtableMethod(factory, idxgiFactoryEnumAdapters1, i, uintptr(unsafe.Pointer(&adapter)))
		if r != 0 || adapter == nil {
			break // DXGI_ERROR_NOT_FOUND ends the list
		}
		var desc dxgiAdapterDesc
		if hr := vtableMethod(adapter, idxgiAdapterGetDesc1, uintptr(unsafe.Pointer(&desc))); hr != 0 {
			vtableMethod(adapter, 2)
			continue
		}
		vtableMethod(adapter, 2)
		if desc.Flags&2 != 0 { // DXGI_ADAPTER_FLAG_SOFTWARE: the WARP rasterizer
			continue
		}
		out = append(out, dxgiAdapter{
			desc: desc,
			luid: uint64(desc.Luid.High)<<32 | uint64(desc.Luid.Low),
			name: syscall.UTF16ToString(desc.Description[:]),
		})
	}
	return out, nil
}
