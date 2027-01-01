//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("foxplay-hevc-diag requires Windows x64 (amd64).")
}
