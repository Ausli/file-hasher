//go:build benchsha256 && !(linux && amd64)

package main

// dropFileCache 在非 linux/amd64 平台不可用，返回 supported=false 让基准跳过冷文件子项。
func dropFileCache(string) (supported bool, err error) {
	return false, nil
}
