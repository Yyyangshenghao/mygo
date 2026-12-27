//go:build windows

package d3d11

import (
	"syscall"
	"time"
	"unsafe"
)

// Measure starts or stops timing GPU draws and Present for this renderer.
func (r *Renderer) Measure(on bool) {
	r.cost.measure = on
	r.presentTook, r.cost.gpuTook = 0, nil
}

// Measured returns the timings since the last call.
func (r *Renderer) Measured() (time.Duration, []time.Duration) {
	p, g := r.presentTook, r.cost.gpuTook
	r.presentTook, r.cost.gpuTook = 0, nil
	return p, g
}

// Adapter is the GPU a renderer draws with.
type Adapter struct {
	Name           string
	Vendor, Device uint32
	Memory         uint64
	// Software tells that it is Windows' software rasterizer, which a
	// remote or virtual display may give as its adapter: Renderer.Software
	// tells only of the device made for lack of any other.
	Software bool
}

// Adapter returns the GPU r draws with, and false when DXGI does not tell.
func (r *Renderer) Adapter() (Adapter, bool) {
	const getAdapter, getDesc = 7, 8 // IDXGIDevice, IDXGIAdapter
	if r.device == 0 {
		return Adapter{}, false
	}
	var dev, adapter uintptr
	if failed(call(r.device, 0, uintptr(unsafe.Pointer(&iidIDXGIDevice)), uintptr(unsafe.Pointer(&dev)))) {
		return Adapter{}, false
	}
	defer free(&dev)
	if failed(call(dev, getAdapter, uintptr(unsafe.Pointer(&adapter)))) {
		return Adapter{}, false
	}
	defer free(&adapter)
	var d struct { // DXGI_ADAPTER_DESC
		description                      [128]uint16
		vendor, device, subSys, revision uint32
		video, system, shared            uintptr
		luid                             [2]uint32
	}
	if failed(call(adapter, getDesc, uintptr(unsafe.Pointer(&d)))) {
		return Adapter{}, false
	}
	const microsoft, basicRender = 0x1414, 0x8c // Microsoft Basic Render Driver
	return Adapter{Name: syscall.UTF16ToString(d.description[:]), Vendor: d.vendor, Device: d.device, Memory: uint64(d.video),
		Software: r.warp || d.vendor == microsoft && d.device == basicRender}, true
}
