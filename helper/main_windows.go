//go:build windows

// Windows 用：小さなウィンドウを開き、Raw Input でマウスの移動量を受け取る。
// ウィンドウを閉じるとアプリも終了する。
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")

	pRegisterClassExW        = user32.NewProc("RegisterClassExW")
	pCreateWindowExW         = user32.NewProc("CreateWindowExW")
	pDefWindowProcW          = user32.NewProc("DefWindowProcW")
	pGetMessageW             = user32.NewProc("GetMessageW")
	pIsDialogMessageW        = user32.NewProc("IsDialogMessageW")
	pTranslateMessage        = user32.NewProc("TranslateMessage")
	pDispatchMessageW        = user32.NewProc("DispatchMessageW")
	pPostQuitMessage         = user32.NewProc("PostQuitMessage")
	pDestroyWindow           = user32.NewProc("DestroyWindow")
	pShowWindow              = user32.NewProc("ShowWindow")
	pUpdateWindow            = user32.NewProc("UpdateWindow")
	pSetWindowTextW          = user32.NewProc("SetWindowTextW")
	pSendMessageW            = user32.NewProc("SendMessageW")
	pSetTimer                = user32.NewProc("SetTimer")
	pAdjustWindowRect        = user32.NewProc("AdjustWindowRect")
	pRegisterRawInputDevices = user32.NewProc("RegisterRawInputDevices")
	pGetRawInputData         = user32.NewProc("GetRawInputData")
	pGetCursorInfo           = user32.NewProc("GetCursorInfo")
	pGetAsyncKeyState        = user32.NewProc("GetAsyncKeyState")
	pGetUserDefaultUILang    = kernel32.NewProc("GetUserDefaultUILanguage")
	pLCIDToLocaleName        = kernel32.NewProc("LCIDToLocaleName")
	pGetSystemMetrics        = user32.NewProc("GetSystemMetrics")
	pLoadIconW               = user32.NewProc("LoadIconW")
	pLoadImageW              = user32.NewProc("LoadImageW")
	pLoadCursorW             = user32.NewProc("LoadCursorW")
	pMessageBoxW             = user32.NewProc("MessageBoxW")
	pSetProcessDPIAware      = user32.NewProc("SetProcessDPIAware")
	pGetDC                   = user32.NewProc("GetDC")
	pReleaseDC               = user32.NewProc("ReleaseDC")
	pGetDlgCtrlID            = user32.NewProc("GetDlgCtrlID")
	pOpenClipboard           = user32.NewProc("OpenClipboard")
	pEmptyClipboard          = user32.NewProc("EmptyClipboard")
	pSetClipboardData        = user32.NewProc("SetClipboardData")
	pCloseClipboard          = user32.NewProc("CloseClipboard")
	pGetDeviceCaps           = gdi32.NewProc("GetDeviceCaps")
	pCreateFontW             = gdi32.NewProc("CreateFontW")
	pCreateSolidBrush        = gdi32.NewProc("CreateSolidBrush")
	pSetTextColor            = gdi32.NewProc("SetTextColor")
	pSetBkColor              = gdi32.NewProc("SetBkColor")
	pGetModuleHandleW        = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW            = kernel32.NewProc("CreateMutexW")
	pGlobalAlloc             = kernel32.NewProc("GlobalAlloc")
	pGlobalLock              = kernel32.NewProc("GlobalLock")
	pGlobalUnlock            = kernel32.NewProc("GlobalUnlock")
	pCreateActCtxW           = kernel32.NewProc("CreateActCtxW")
	pActivateActCtx          = kernel32.NewProc("ActivateActCtx")
	pShellExecuteW           = shell32.NewProc("ShellExecuteW")
	pInitCommonControlsEx    = comctl32.NewProc("InitCommonControlsEx")
)

const (
	wmDestroy        = 0x0002
	wmSetFont        = 0x0030
	wmCommand        = 0x0111
	wmTimer          = 0x0113
	wmCtlColorStatic = 0x0138
	wmInput          = 0x00FF
	ridInput         = 0x10000003
	ridevInputSink   = 0x00000100
	rimTypeMouse     = 0
	wsChild          = 0x40000000
	wsVisible        = 0x10000000
	wsTabStop        = 0x00010000
	wsMainWindow     = 0x00C00000 | 0x00080000 | 0x00020000 // キャプション・閉じる・最小化
	bsPushButton     = 0x0
	bsDefPushButton  = 0x1
	idiApp           = 32512
	idcArrow         = 32512
	mbIconError      = 0x10
	mbIconInfo       = 0x40
	errAlready       = 183
	idOpen           = 101
	idCopy           = 102
	idQuit           = 103
	idStatus         = 201
	idNote           = 202
	idFlash          = 203
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ x, y int32 }

type rect struct{ left, top, right, bottom int32 }

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
	private uint32
}

type rawInputDevice struct {
	usagePage uint16
	usage     uint16
	flags     uint32
	target    uintptr
}

type cursorInfo struct {
	cbSize  uint32
	flags   uint32
	hCursor uintptr
	pos     point
}

type actCtx struct {
	cbSize                 uint32
	dwFlags                uint32
	lpSource               *uint16
	wProcessorArchitecture uint16
	wLangId                uint16
	lpAssemblyDirectory    *uint16
	lpResourceName         *uint16
	lpApplicationName      *uint16
	hModule                uintptr
}

func utf16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func ptr(s string) uintptr   { return uintptr(unsafe.Pointer(utf16(s))) }

func messageBox(text string, flags uintptr) {
	pMessageBoxW.Call(0, ptr(text), ptr("BlockTuber"), flags)
}

// ---- マウス入力 ----

type winInput struct{ dx, dy int32 }

func (w *winInput) takeDelta() (int32, int32) {
	return atomic.SwapInt32(&w.dx, 0), atomic.SwapInt32(&w.dy, 0)
}

func (w *winInput) cursor() (bool, float64, float64) {
	ci := cursorInfo{cbSize: uint32(unsafe.Sizeof(cursorInfo{}))}
	if r, _, _ := pGetCursorInfo.Call(uintptr(unsafe.Pointer(&ci))); r == 0 {
		return false, 0.5, 0.5
	}
	// ゲーム中はカーソルが消える（非表示 or カーソル画像なし）
	showing := ci.flags&1 != 0 && ci.hCursor != 0
	vx, _, _ := pGetSystemMetrics.Call(76)
	vy, _, _ := pGetSystemMetrics.Call(77)
	vw, _, _ := pGetSystemMetrics.Call(78)
	vh, _, _ := pGetSystemMetrics.Call(79)
	if int32(vw) <= 0 || int32(vh) <= 0 {
		return showing, 0.5, 0.5
	}
	return showing, float64(ci.pos.x-int32(vx)) / float64(int32(vw)), float64(ci.pos.y-int32(vy)) / float64(int32(vh))
}

var (
	input   = &winInput{}
	theHub  *hub
	theData *store
	rawBuf  = make([]byte, 256)

	hStatus, hFlash  uintptr
	brushWhite       uintptr
	flashLeft        int
	colorOK, colorNG uintptr
	lastViews        = -1
)

// 押し続けている印があるボタンが、本当に今も押されているか確かめる（マウスの左右のボタンだけ。キーボードは見ない）。
// 「離した」の知らせが届かないことがあり（別のウィンドウを押したときなど）、そのままだと腕を振り続けてしまうため
func init() {
	// Windows の表示言語（"ja-JP" など）。画面の言語を「自動」にしたときに使う
	osLangCode = func() string {
		id, _, _ := pGetUserDefaultUILang.Call()
		buf := make([]uint16, 85) // LOCALE_NAME_MAX_LENGTH
		if n, _, _ := pLCIDToLocaleName.Call(id&0xffff, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); n == 0 {
			return ""
		}
		return syscall.UTF16ToString(buf)
	}
	stillHeld = func(mask uint32) uint32 {
		const vkLButton, vkRButton = 0x01, 0x02
		if mask&1 != 0 {
			if r, _, _ := pGetAsyncKeyState.Call(vkLButton); r&0x8000 == 0 {
				mask &^= 1
			}
		}
		if mask&2 != 0 {
			if r, _, _ := pGetAsyncKeyState.Call(vkRButton); r&0x8000 == 0 {
				mask &^= 2
			}
		}
		return mask
	}
}

func onRawInput(lParam uintptr) {
	size := uint32(len(rawBuf))
	r, _, _ := pGetRawInputData.Call(lParam, ridInput, uintptr(unsafe.Pointer(&rawBuf[0])), uintptr(unsafe.Pointer(&size)), 24)
	if int32(r) <= 0 || size < 40 {
		return
	}
	if *(*uint32)(unsafe.Pointer(&rawBuf[0])) == rimTypeKbd {
		onRawKey(rawBuf) // キーボードを読む版だけ。決めたキー以外はこの中で捨てる（通常版は何もしない）
		return
	}
	if *(*uint32)(unsafe.Pointer(&rawBuf[0])) != rimTypeMouse || size < 44 {
		return
	}
	countClicks(*(*uint16)(unsafe.Pointer(&rawBuf[28])))    // ボタンを押した回数だけ（設定が OFF なら数えない）
	onMouseButtons(*(*uint16)(unsafe.Pointer(&rawBuf[28]))) // キーボードを読む版だけ：しゃがむボタンにしたサイドボタン（通常版は何もしない）
	if *(*uint16)(unsafe.Pointer(&rawBuf[24]))&1 != 0 {     // 絶対座標（ペンタブ・リモート操作など）は無視
		return
	}
	atomic.AddInt32(&input.dx, *(*int32)(unsafe.Pointer(&rawBuf[36])))
	atomic.AddInt32(&input.dy, *(*int32)(unsafe.Pointer(&rawBuf[40])))
}

func openSettings() {
	pShellExecuteW.Call(0, ptr("open"), ptr(baseURL+"/"), 0, 0, 1)
}

func copyText(hwnd uintptr, s string) bool {
	u, _ := syscall.UTF16FromString(s)
	size := uintptr(len(u) * 2)
	hMem, _, _ := pGlobalAlloc.Call(0x0002, size) // GMEM_MOVEABLE
	if hMem == 0 {
		return false
	}
	p, _, _ := pGlobalLock.Call(hMem)
	dst := *(*unsafe.Pointer)(unsafe.Pointer(&p)) // GlobalLock が返したメモリ
	copy(unsafe.Slice((*uint16)(dst), len(u)), u)
	pGlobalUnlock.Call(hMem)
	if r, _, _ := pOpenClipboard.Call(hwnd); r == 0 {
		return false
	}
	pEmptyClipboard.Call()
	r, _, _ := pSetClipboardData.Call(13, hMem) // CF_UNICODETEXT
	pCloseClipboard.Call()
	return r != 0
}

func refreshStatus() {
	views, _ := theHub.counts()
	if views == lastViews {
		return
	}
	lastViews = views
	text := T("app.statusWaiting")
	if views > 0 {
		text = T("app.statusObs", "n", fmt.Sprint(views))
	}
	pSetWindowTextW.Call(hStatus, ptr(text))
}

func wndProc(hwnd uintptr, m uint32, wParam, lParam uintptr) uintptr {
	switch m {
	case wmInput:
		onRawInput(lParam)
	case wmSetKeyboard:
		applyKeyboard(hwnd, wParam != 0)
		return 0
	case wmCommand:
		switch wParam & 0xffff {
		case idOpen:
			openSettings()
		case idCopy:
			text := T("app.copyNg")
			if copyText(hwnd, viewURL) {
				text = T("app.copyOk")
			}
			pSetWindowTextW.Call(hFlash, ptr(text))
			flashLeft = 5
		case idQuit:
			pDestroyWindow.Call(hwnd)
		}
		return 0
	case wmTimer:
		refreshStatus()
		if flashLeft > 0 {
			flashLeft--
			if flashLeft == 0 {
				pSetWindowTextW.Call(hFlash, ptr(""))
			}
		}
		return 0
	case wmCtlColorStatic:
		// 背景を白に、状態の行だけ色を付ける
		pSetBkColor.Call(wParam, 0xFFFFFF)
		id, _, _ := pGetDlgCtrlID.Call(lParam)
		switch id {
		case idStatus:
			if lastViews > 0 {
				pSetTextColor.Call(wParam, colorOK)
			} else {
				pSetTextColor.Call(wParam, colorNG)
			}
		case idNote, idFlash:
			pSetTextColor.Call(wParam, 0x666666)
		}
		return brushWhite
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(m), wParam, lParam)
	return r
}

// ボタンなどを今風の見た目にする（マニフェストを一時ファイルに書いて有効化）
func enableVisualStyles() {
	manifest := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
<dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency>
</assembly>`
	path := filepath.Join(os.TempDir(), "blocktuber.manifest")
	if os.WriteFile(path, []byte(manifest), 0o644) != nil {
		return
	}
	ac := actCtx{lpSource: utf16(path)}
	ac.cbSize = uint32(unsafe.Sizeof(ac))
	h, _, _ := pCreateActCtxW.Call(uintptr(unsafe.Pointer(&ac)))
	if h == ^uintptr(0) {
		return
	}
	var cookie uintptr
	pActivateActCtx.Call(h, uintptr(unsafe.Pointer(&cookie)))
	icc := [2]uint32{8, 0x4000} // ICC_STANDARD_CLASSES
	pInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))
}

func main() {
	runtime.LockOSThread()
	initLang() // 画面の言語（メッセージにも使うので最初に）

	// 二重起動の防止
	_, _, err := pCreateMutexW.Call(0, 0, ptr("Local\\BlockTuberHelper"))
	if errno, ok := err.(syscall.Errno); ok && errno == errAlready {
		messageBox(T("app.alreadyRunning"), mbIconInfo)
		return
	}

	theData = newStore()
	theHub = newHub(theData)
	setupLog()
	if err := startServer(theHub); err != nil {
		messageBox(T("app.portFail", "port", port)+"\n\n"+err.Error(), mbIconError)
		return
	}

	pSetProcessDPIAware.Call()
	enableVisualStyles()

	dc, _, _ := pGetDC.Call(0)
	dpi, _, _ := pGetDeviceCaps.Call(dc, 90) // LOGPIXELSY
	pReleaseDC.Call(0, dc)
	if dpi == 0 {
		dpi = 96
	}
	screenDPI = int(dpi)
	hInst, _, _ := pGetModuleHandleW.Call(0)

	go pump(theHub, input)

	// WebView2 があればウィンドウの中に設定ページを表示する。無ければ小さなウィンドウ＋ブラウザ。
	// 起動オプション --browser を付けると、WebView2 があっても小さなウィンドウ＋ブラウザにする
	// （WebView2 の無い PC での動きの確認用。WebView2 の調子が悪いときの逃げ道にもなる）。
	if hasArg("--browser") || !runWebViewWindow(hInst) {
		runSmallWindow(hInst)
	}
	theData.flush()
}

var screenDPI = 96

func hasArg(name string) bool {
	for _, a := range os.Args[1:] {
		if strings.EqualFold(a, name) {
			return true
		}
	}
	return false
}

// 96dpi 基準の大きさを、今の画面の拡大率に合わせる
func sc(v int) uintptr { return uintptr(v * screenDPI / 96) }

// ログは設定と同じフォルダに残す（WebView2 の起動に失敗したときの原因調べ用）
func setupLog() {
	dir := filepath.Dir(theData.path)
	os.MkdirAll(dir, 0o755)
	f, err := os.OpenFile(filepath.Join(dir, "helper.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err == nil {
		log.SetOutput(f)
	}
}

// exe に埋め込んだアイコン（リソース番号 1。cmd/makeicon で作成）。無ければ Windows 標準のアイコン。
// small が true ならタイトルバー用の小さいサイズ。
func appIcon(hInst uintptr, small bool) uintptr {
	w, h := uintptr(0), uintptr(0)
	if small {
		w, _, _ = pGetSystemMetrics.Call(49) // SM_CXSMICON
		h, _, _ = pGetSystemMetrics.Call(50) // SM_CYSMICON
	} else {
		w, _, _ = pGetSystemMetrics.Call(11) // SM_CXICON
		h, _, _ = pGetSystemMetrics.Call(12) // SM_CYICON
	}
	if ic, _, _ := pLoadImageW.Call(hInst, 1, 1, w, h, 0); ic != 0 { // IMAGE_ICON
		return ic
	}
	ic, _, _ := pLoadIconW.Call(0, idiApp)
	return ic
}

// マウスの移動量を、ゲームが手前にあっても受け取る（キーボードは登録しない）
func registerRawMouse(hwnd uintptr) bool {
	dev := rawInputDevice{usagePage: 0x01, usage: 0x02, flags: ridevInputSink, target: hwnd}
	r, _, _ := pRegisterRawInputDevices.Call(uintptr(unsafe.Pointer(&dev)), 1, unsafe.Sizeof(dev))
	return r != 0
}

// WebView2 が使えないときの小さなウィンドウ（状態表示・設定を開く・URLコピー・終了）
func runSmallWindow(hInst uintptr) {
	font := func(px, weight int) uintptr {
		f, _, _ := pCreateFontW.Call(uintptr(-px*screenDPI/96), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, ptr("Yu Gothic UI"))
		return f
	}
	fTitle, fBody, fSmall := font(18, 700), font(14, 400), font(12, 400)
	brushWhite, _, _ = pCreateSolidBrush.Call(0xFFFFFF)
	colorOK, colorNG = 0x2E7D32, 0x1A6FD6 // BGR：緑、オレンジ

	arrow, _, _ := pLoadCursorW.Call(0, idcArrow)
	className := utf16("BlockTuberSmallWnd")
	wc := wndClassEx{lpfnWndProc: syscall.NewCallback(wndProc), hInstance: hInst, hIcon: appIcon(hInst, false), hCursor: arrow, hbrBackground: brushWhite, lpszClassName: className, hIconSm: appIcon(hInst, true)}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	// クライアント領域 380×212 になるようウィンドウの大きさを決め、画面中央に置く
	rc := rect{0, 0, int32(sc(380)), int32(sc(212))}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), wsMainWindow, 0)
	w, h := rc.right-rc.left, rc.bottom-rc.top
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	hwnd, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), ptr("BlockTuber "+version),
		wsMainWindow, uintptr((int32(sw)-w)/2), uintptr((int32(sh)-h)/2), uintptr(w), uintptr(h), 0, 0, hInst, 0)
	if hwnd == 0 {
		messageBox(T("app.windowFail"), mbIconError)
		return
	}

	child := func(class, text string, style uintptr, x, y, cw, ch int, id uintptr, f uintptr) uintptr {
		c, _, _ := pCreateWindowExW.Call(0, ptr(class), ptr(text), wsChild|wsVisible|style, sc(x), sc(y), sc(cw), sc(ch), hwnd, id, hInst, 0)
		pSendMessageW.Call(c, wmSetFont, f, 1)
		return c
	}
	child("STATIC", "BlockTuber", 0, 20, 16, 340, 26, 0, fTitle)
	hStatus = child("STATIC", T("app.running"), 0, 20, 46, 340, 22, idStatus, fBody)
	child("BUTTON", T("app.openSettings"), wsTabStop|bsDefPushButton, 20, 80, 164, 36, idOpen, fBody)
	child("BUTTON", T("app.copy"), wsTabStop|bsPushButton, 196, 80, 164, 36, idCopy, fBody)
	hFlash = child("STATIC", "", 0, 20, 122, 340, 20, idFlash, fSmall)
	child("STATIC", T("app.note", "url", viewURL), 0, 20, 146, 340, 40, idNote, fSmall)
	child("BUTTON", T("app.quit"), wsTabStop|bsPushButton, 280, 176, 80, 28, idQuit, fBody)

	if !registerRawMouse(hwnd) {
		messageBox(T("app.mouseFail"), mbIconError)
		return
	}
	startKeyboardIfWanted(hwnd)

	pShowWindow.Call(hwnd, 5) // SW_SHOW
	pUpdateWindow.Call(hwnd)
	pSetTimer.Call(hwnd, 1, 1000, 0)
	refreshStatus()

	// はじめて使うときは、設定ページを自動で開く
	if theData.get() == nil {
		openSettings()
	}

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := pIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue // Tab キーでボタンを移動できるように
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}
