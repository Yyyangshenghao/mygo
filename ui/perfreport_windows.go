package ui

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu/d3d11"
	"github.com/egoist/mygo/internal/gpu/d3d11/device"
)

func init() {
	perfPlatform = perfWindows
}

func perfWindows(h *windowHost) (out []string) {
	sys := device.SystemDir()
	user32, kernel32 := syscall.NewLazyDLL(sys+`\user32.dll`), syscall.NewLazyDLL(sys+`\kernel32.dll`)
	yes := func(b bool) string {
		if b {
			return "是"
		}
		return "否"
	}
	if r, ok := h.gpu.(*d3d11.Renderer); ok {
		if a, ok := r.Adapter(); ok {
			out = append(out, fmt.Sprintf("显卡：%s（厂商 %04x，设备 %04x，显存 %d MB），实为软件渲染：%s", a.Name, a.Vendor, a.Device, a.Memory>>20, yes(a.Software)))
		}
	}
	const remoteSession = 0x1000 // SM_REMOTESESSION
	remote, _, _ := user32.NewProc("GetSystemMetrics").Call(remoteSession)
	out = append(out, "远程桌面会话："+yes(remote != 0))
	// OSVERSIONINFOW; RtlGetVersion tells the truth whatever the manifest.
	v := struct {
		size, major, minor, build, platform uint32
		pack                                [128]uint16
	}{}
	v.size = uint32(unsafe.Sizeof(v))
	syscall.NewLazyDLL(sys + `\ntdll.dll`).NewProc("RtlGetVersion").Call(uintptr(unsafe.Pointer(&v)))
	out = append(out, fmt.Sprintf("Windows %d.%d.%d，逻辑处理器 %d 个", v.major, v.minor, v.build, runtime.NumCPU()))
	var power struct {
		ac, flag, percent, saver byte
		left, full               uint32
	}
	if ok, _, _ := kernel32.NewProc("GetSystemPowerStatus").Call(uintptr(unsafe.Pointer(&power))); ok != 0 {
		out = append(out, fmt.Sprintf("用电池：%s，省电模式：%s", yes(power.ac == 0), yes(power.saver == 1)))
	}
	uia := syscall.NewLazyDLL(sys + `\uiautomationcore.dll`).NewProc("UiaClientsAreListening")
	if uia.Find() == nil {
		r, _, _ := uia.Call()
		out = append(out, "有程序在监听界面变化（UIA）："+yes(r != 0))
	}
	return out
}
