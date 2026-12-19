# Local Gio patch

`app/os_windows.go`: when `GetPointerInfo` fails (observed under Wine, where
Windows pointer messages are delivered but `GetPointerInfo` returns
`ERROR_INVALID_PARAMETER`), Gio used to panic in its window-procedure
goroutine. The patched copy synthesises a mouse pointer event from the
message kind and `GetKeyState` instead, and treats wheel `GetPointerInfo`
failures as zero buttons rather than panicking.

`app/os_windows.go` / `app/internal/windows/windows.go`: when no icon is
available at `IDI_APPLICATION` or resource ID 1, the window class now loads the
first `RT_GROUP_ICON` resource enumerated from the executable. Resource
compilers do not always assign icon group ID 1, which left the title bar and
taskbar with the generic placeholder icon.

`app/os_x11.go` / `app/os_wayland.go`: track user-driven window mode changes
from the window manager. X11 now observes `_NET_WM_STATE` property updates and
Wayland parses the `xdg_toplevel.configure` state array, updating
`Config.Mode` so maximized/fullscreen can be persisted and restored. X11 also
queries the current state on configure events.
