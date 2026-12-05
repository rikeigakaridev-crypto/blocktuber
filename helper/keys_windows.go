//go:build windows && keyboard

// キーボードを読む版（blocktuber-keyboard.exe）だけに入る部分。`go build -tags keyboard` でビルドする。
// 通常の blocktuber.exe には入らない（keys_none_windows.go の空の部品が代わりに入り、キーボードを一切読まない）。
//
// 設定画面で ON にした種類のキーがあるときだけ Raw Input にキーボードを登録し、ON にした種類のキーが
// 押されているかどうかだけを覚える。種類は「W・A・S・D（歩く）」「スペース（ジャンプ）」
// 「しゃがむキー（設定で選んだキー 1 つ。マウスのサイドボタンも選べる）」の 3 つで、それぞれ別に ON／OFF できる。
// しゃがむキーも「押されているか」だけで、一緒に押したキーは読まない。
// それ以外のキー（OFF にした種類のキーも）は、受け取った時点で捨てる（覚えない・送らない・保存しない）。
// 表示ページへは、マウスの情報と一緒に "k"（押されているキーのビット）だけを送る。
package main

import (
	"fmt"
	"strconv"
	"strings"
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
	crouchVK    uint32 // しゃがむキーの仮想キーコード（0x10 = Shift、0x11 = Ctrl など、0 = 読まない）
	crouchXB    uint32 // しゃがむボタンにしたマウスのサイドボタン（1 = 戻る、2 = 進む、0 = 使わない）
	allowedKeys uint32 // ON にした種類のキーのビット（15 = W・A・S・D、16 = スペース、32 = しゃがむキー）
	kbdOn       int32
	mainHwnd    uintptr // 今表示しているウィンドウ（キーボードの登録先）
)

// 見るキー（仮想キーコード → ビット）。これとしゃがむキー以外は捨てる。
var watchedKeys = map[uint16]uint32{0x57: 1, 0x41: 2, 0x53: 4, 0x44: 8, 0x20: 16}

var pPostMessageW = user32.NewProc("PostMessageW")

func init() {
	keyboardBuild = true
	keyFields = func() string {
		checkCrouchButton()
		return fmt.Sprintf(`,"k":%d`, atomic.LoadUint32(&keysMask))
	}
	setKeyGroups = func(walk, jump bool, crouch string) bool {
		allow := uint32(0)
		if walk {
			allow |= 15
		}
		if jump {
			allow |= 16
		}
		vk, xb := parseCrouchKey(crouch)
		if vk != 0 || xb != 0 {
			allow |= 32
		}
		oldVK := atomic.SwapUint32(&crouchVK, vk)
		oldXB := atomic.SwapUint32(&crouchXB, xb)
		atomic.StoreUint32(&allowedKeys, allow)
		for { // OFF にした種類と、変えたしゃがむキーの「押されている」印を消す
			old := atomic.LoadUint32(&keysMask)
			nw := old & allow
			if oldVK != vk || oldXB != xb {
				nw &^= 32
			}
			if atomic.CompareAndSwapUint32(&keysMask, old, nw) {
				break
			}
		}
		return allow&31 != 0 || vk != 0 // キーボードを読む必要があるか（サイドボタンだけならキーボードは読まない）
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

// しゃがむキーの設定の値 → 仮想キーコードか、マウスのサイドボタンの番号。
// "shift" / "ctrl" / "vk<番号>"（設定画面で押したキー）/ "xb1"（戻る）/ "xb2"（進む）。
// 歩く・ジャンプのキー、Windows キー、日本語入力の切り替えキー、マウスのボタンは使えない（0 を返す）。
func parseCrouchKey(s string) (vk, xb uint32) {
	switch s {
	case "shift":
		return 0x10, 0
	case "ctrl":
		return 0x11, 0
	case "xb1":
		return 0, 1
	case "xb2":
		return 0, 2
	}
	if !strings.HasPrefix(s, "vk") {
		return 0, 0
	}
	n, err := strconv.Atoi(s[2:])
	if err != nil || !crouchKeyAllowed(n) {
		return 0, 0
	}
	return uint32(n), 0
}

func crouchKeyAllowed(n int) bool {
	switch {
	case n < 0x08 || n > 0xFE: // マウスのボタンなど
		return false
	case n >= 0x15 && n <= 0x19, n >= 0x1C && n <= 0x1F, n == 0xE5, n >= 0xF0 && n <= 0xF6: // 日本語入力の切り替えなど
		return false
	case n == 0x5B || n == 0x5C || n == 0x1B: // Windows キー、Esc
		return false
	}
	_, used := watchedKeys[uint16(n)] // W・A・S・D・スペース
	return !used
}

// マウスのボタン（Raw Input の usButtonFlags）：しゃがむボタンにしたサイドボタンだけを見る。
// 戻る：押した = 0x0040、離した = 0x0080。進む：押した = 0x0100、離した = 0x0200
func onMouseButtons(flags uint16) {
	xb := atomic.LoadUint32(&crouchXB)
	if xb == 0 || atomic.LoadUint32(&allowedKeys)&32 == 0 {
		return
	}
	down, up := uint16(0x0040), uint16(0x0080)
	if xb == 2 {
		down, up = 0x0100, 0x0200
	}
	if flags&(down|up) == 0 {
		return
	}
	setCrouchBit(flags&down != 0 && flags&up == 0)
}

// サイドボタンの「離した」の知らせが届かなかったときに、しゃがみっぱなしにならないよう確かめる（押している印があるときだけ）
func checkCrouchButton() {
	xb := atomic.LoadUint32(&crouchXB)
	if xb == 0 || atomic.LoadUint32(&keysMask)&32 == 0 {
		return
	}
	vk := uintptr(0x05) // VK_XBUTTON1
	if xb == 2 {
		vk = 0x06 // VK_XBUTTON2
	}
	if r, _, _ := pGetAsyncKeyState.Call(vk); r&0x8000 == 0 {
		setCrouchBit(false)
	}
}

func setCrouchBit(on bool) {
	for {
		old := atomic.LoadUint32(&keysMask)
		nw := old &^ 32
		if on {
			nw = old | 32
		}
		if atomic.CompareAndSwapUint32(&keysMask, old, nw) {
			return
		}
	}
}
