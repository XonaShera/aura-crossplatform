// SPDX-License-Identifier: Unlicense OR MIT

//go:build windows && cgo && !novulkan

package app

import (
	"gioui.org/gpu"
	"gioui.org/internal/vk"
)

type winVkContext struct {
	win  *window
	inst vk.Instance
	surf vk.Surface
	ctx  *vkContext
}

func init() {
	drivers = append(drivers, gpuAPI{
		priority: 0,
		initializer: func(w *window) (context, error) {
			inst, err := vk.CreateInstance("VK_KHR_surface", "VK_KHR_win32_surface")
			if err != nil {
				return nil, err
			}
			hwnd, _, _ := w.HWND()
			surf, err := vk.CreateWin32Surface(inst, uintptr(hwnd))
			if err != nil {
				vk.DestroyInstance(inst)
				return nil, err
			}
			ctx, err := newVulkanContext(inst, surf)
			if err != nil {
				vk.DestroySurface(inst, surf)
				vk.DestroyInstance(inst)
				return nil, err
			}
			return &winVkContext{win: w, inst: inst, surf: surf, ctx: ctx}, nil
		},
	})
}

func (c *winVkContext) RenderTarget() (gpu.RenderTarget, error) {
	return c.ctx.RenderTarget()
}

func (c *winVkContext) API() gpu.API {
	return c.ctx.api()
}

func (c *winVkContext) Release() {
	c.ctx.release()
	vk.DestroySurface(c.inst, c.surf)
	vk.DestroyInstance(c.inst)
	*c = winVkContext{}
}

func (c *winVkContext) Present() error {
	return c.ctx.present()
}

func (c *winVkContext) Lock() error {
	return nil
}

func (c *winVkContext) Unlock() {}

func (c *winVkContext) Refresh() error {
	_, w, h := c.win.HWND()
	return c.ctx.refresh(c.surf, w, h)
}
