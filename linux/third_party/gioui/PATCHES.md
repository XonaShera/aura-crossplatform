# Local Gio patch

`app/os_windows.go`: when `GetPointerInfo` fails (observed under Wine, where
Windows pointer messages are delivered but `GetPointerInfo` returns
`ERROR_INVALID_PARAMETER`), Gio used to panic in its window-procedure
goroutine. The patched copy synthesises a mouse pointer event from the
message kind and `GetKeyState` instead, and treats wheel `GetPointerInfo`
failures as zero buttons rather than panicking.
