//go:build windows && keyboard

// キーボードを読む版（blocktuber-keyboard.exe）だけに入る部分。`go build -tags keyboard` でビルドする。
// 通常の blocktuber.exe には入らない（keys_none_windows.go の空の部品が代わりに入り、キーボードを一切読まない）。
//
// 設定画面で ON にした種類のキーがあるときだけ Raw Input にキーボードを登録し、ON にした種類のキーが
// 押されているかどうかだけを覚える。種類は「W・A・S・D（歩く）」「スペース（ジャンプ）」
// 「しゃがむキー（設定で選んだ Shift か Ctrl のどちらか 1 つ）」の 3 つで、それぞれ別に ON／OFF できる。
// Shift・Ctrl は「押されているか」だけで、一緒に押したキーは読まない。
// それ以外のキー（OFF にした種類のキーも）は、受け取った時点で捨てる（覚えない・送らない・保存しない）。
// 表示ページへは、マウスの情報と一緒に "k"（押されているキーのビット）だけを送る。
package main

import (
	"fmt"
	"sync/atomic"
	"unsafe"
)

const (
	wmApp         = 0x8000
	wmSetKeyboard = wmApp + 1 // wParam: 1 = 読み取り開始、0 = 停止（ウィンドウのスレッドで登録するため）
	rimTypeKbd    = 1
	ridevRemove   = 0x00000001
)

var (
	wantKbd     int32  // ON にした種類のキーがあるか
	keysMask    uint32 // 1=W 2=A 4=S 8=D 16=スペース 32=しゃがむキー
	crouchVK    uint32 // しゃがむキーの仮想キーコード（0x10 = Shift、0x11 = Ctrl、0 = 読まない）
	allowedKeys uint32 // ON にした種類のキーのビット（15 = W・A・S・D、16 = スペース、32 = しゃがむキー）
	kbdOn       int32
	mainHwnd    uintptr // 今表示しているウィンドウ（キーボードの登録先）
)

// 見るキー（仮想キーコード → ビット）。これとしゃがむキー以外は捨てる。
var watchedKeys = map[uint16]uint32{0x57: 1, 0x41: 2, 0x53: 4, 0x44: 8, 0x20: 16}

var pPostMessageW = user32.NewProc("PostMessageW")

func init() {
	keyboardBuild = true
	keyFields = func() string { return fmt.Sprintf(`,"k":%d`, atomic.LoadUint32(&keysMask)) }
	setKeyGroups = func(walk, jump bool, crouch string) {
		allow, vk := uint32(0), uint32(0)
		if walk {
			allow |= 15
		}
		if jump {
			allow |= 16
		}
		switch crouch {
		case "shift":
			vk, allow = 0x10, allow|32
		case "ctrl":
			vk, allow = 0x11, allow|32
		}
		oldVK := atomic.SwapUint32(&crouchVK, vk)
		atomic.StoreUint32(&allowedKeys, allow)
		for { // OFF にした種類と、変えたしゃがむキーの「押されている」印を消す
			old := atomic.LoadUint32(&keysMask)
			nw := old & allow
			if oldVK != vk {
				nw &^= 32
			}
			if atomic.CompareAndSwapUint32(&keysMask, old, nw) {
				break
			}
		}
	}
	setKeyboard = func(on bool) {
		v := int32(0)
		if on {
			v = 1
		}
		if atomic.SwapInt32(&wantKbd, v) == v {
			return // 変わっていない（設定を保存するたびに呼ばれるため）
		}
		if mainHwnd != 0 {
			w := uintptr(0)
			if on {
				w = 1
			}
			pPostMessageW.Call(mainHwnd, wmSetKeyboard, w, 0)
		}
	}
}

// ウィンドウのスレッドで呼ばれる：キーボードの読み取りを始める／止める
func applyKeyboard(hwnd uintptr, on bool) {
	dev := rawInputDevice{usagePage: 0x01, usage: 0x06, flags: ridevInputSink, target: hwnd}
	if !on {
		dev.flags, dev.target = ridevRemove, 0
		atomic.StoreUint32(&keysMask, 0)
	}
	r, _, _ := pRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev))
	if r != 0 {
		v := int32(0)
		if on {
			v = 1
		}
		atomic.StoreInt32(&kbdOn, v)
	}
}

// ウィンドウを作ったときに、設定どおりにキーボードの読み取りを始める
func startKeyboardIfWanted(hwnd uintptr) {
	mainHwnd = hwnd
	if atomic.LoadInt32(&wantKbd) != 0 {
		applyKeyboard(hwnd, true)
	}
}

// Raw Input のキーボードの中身（RAWKEYBOARD：見出し 24 バイトのあと MakeCode, Flags, Reserved, VKey）
func onRawKey(buf []byte) {
	if atomic.LoadInt32(&kbdOn) == 0 {
		return
	}
	vkey := *(*uint16)(unsafe.Pointer(&buf[30]))
	bit, ok := watchedKeys[vkey]
	if !ok {
		if c := atomic.LoadUint32(&crouchVK); c == 0 || uint32(vkey) != c {
			return // 見ないキーは捨てる
		}
		bit = 32
	}
	if bit&atomic.LoadUint32(&allowedKeys) == 0 {
		return // OFF にした種類のキーは捨てる
	}
	up := *(*uint16)(unsafe.Pointer(&buf[26]))&1 != 0 // RI_KEY_BREAK
	for {
		old := atomic.LoadUint32(&keysMask)
		nw := old | bit
		if up {
			nw = old &^ bit
		}
		if atomic.CompareAndSwapUint32(&keysMask, old, nw) {
			return
		}
	}
}
