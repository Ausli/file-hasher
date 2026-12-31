//go:build !(linux && amd64)

package benchutil

// DropFileCache 在非 linux/amd64 平台不可用，返回 supported=false 让基准跳过冷文件子项。
func DropFileCache(string) (supported bool, err error) {
	return false, nil
}
