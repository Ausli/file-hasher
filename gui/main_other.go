//go:build !windows

// 非 Windows 平台不提供 GUI 版本；这个空 main 只是为了让 `go build ./...` 在其它平台通过。
package main

func main() {}
