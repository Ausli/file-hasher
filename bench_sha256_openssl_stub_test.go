//go:build benchsha256 && !(linux && cgo)

package main

// benchOpenSSLFactory 在非 Linux/cgo 环境不可用。
var benchOpenSSLFactory func(string) (hashState, error)
