// SPDX-License-Identifier: Unlicense OR MIT

//go:build windows && !novulkan

package vk

/*
#cgo windows CFLAGS: -I${SRCDIR}/include

#define WIN32_LEAN_AND_MEAN
#define VK_USE_PLATFORM_WIN32_KHR
#define VK_NO_PROTOTYPES 1
#define VK_DEFINE_NON_DISPATCHABLE_HANDLE(object) typedef uint64_t object;
#include <windows.h>
#include <vulkan/vulkan.h>

static VkResult vkCreateWin32Surface(PFN_vkCreateWin32SurfaceKHR f, VkInstance instance, HWND hwnd, const VkAllocationCallbacks *pAllocator, VkSurfaceKHR *pSurface) {
	VkWin32SurfaceCreateInfoKHR info = {0};
	info.sType = VK_STRUCTURE_TYPE_WIN32_SURFACE_CREATE_INFO_KHR;
	info.hinstance = GetModuleHandleW(NULL);
	info.hwnd = hwnd;
	return f(instance, &info, pAllocator, pSurface);
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

var win32Funcs struct {
	vkCreateWin32SurfaceKHR C.PFN_vkCreateWin32SurfaceKHR
}

func init() {
	loadFuncs = append(loadFuncs, func(dlopen func(name string) *[0]byte) {
		win32Funcs.vkCreateWin32SurfaceKHR = dlopen("vkCreateWin32SurfaceKHR")
	})
}

func CreateWin32Surface(inst Instance, hwnd uintptr) (Surface, error) {
	var surf Surface
	if err := vkErr(C.vkCreateWin32Surface(win32Funcs.vkCreateWin32SurfaceKHR, inst, C.HWND(unsafe.Pointer(hwnd)), nil, &surf)); err != nil {
		return 0, fmt.Errorf("vulkan: vkCreateWin32SurfaceKHR: %w", err)
	}
	return surf, nil
}
