//go:build windows && !keyboard

// 通常の blocktuber.exe：キーボードは一切読まない（Raw Input にキーボードを登録しない）。
// キーボードを読む版の部品（keys_windows.go）の代わりに、何もしない部品を置く。
package main

const (
	wmSetKeyboard = 0x8000 + 1 // 使われない（キーボードを読む版と同じ番号を空けておく）
	rimTypeKbd    = 1
)

func applyKeyboard(hwnd uintptr, on bool) {}
func startKeyboardIfWanted(hwnd uintptr)  {}
func onRawKey(buf []byte)                 {}
func onMouseButtons(flags uint16)         {}
