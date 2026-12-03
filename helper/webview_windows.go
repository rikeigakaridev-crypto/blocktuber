//go:build windows

// Windows 用：補助アプリのウィンドウの中に設定ページを表示する（WebView2 を使用）。
// WebView2 は Windows 10/11 に標準で入っている Edge ベースの表示部品。
// 無い PC では false を返し、呼び出し元が小さなウィンドウ＋既定のブラウザに切り替える。
package main

import (
	"log"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
	"github.com/jchv/go-webview2/webviewloader"
)

var (
	pSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")

	web          *edge.Chromium
	webReady     bool // true になるまでは、ウィンドウを閉じてもアプリを終了しない（フォールバックするため）
	webMinW      int32
	webMinH      int32
	webBgColor   = [3]uint8{0x17, 0x15, 0x1c} // 設定ページの背景色（#17151c）
	webWndClass  = "BlockTuberMainWnd"
	webWndTitle  = "BlockTuber"
	webInitWidth = 1180 // 96dpi 基準のクライアント領域
	webInitH     = 780
)

const (
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmActivate      = 0x0006
	wmGetMinMaxInfo = 0x0024
	wsOverlappedWnd = 0x00CF0000 // 普通の大きさを変えられるウィンドウ
	spiGetWorkArea  = 0x0030
	swShowNormal    = 1
)

type minMaxInfo struct {
	reserved, maxSize, maxPosition, minTrackSize, maxTrackSize point
}

func webWndProc(hwnd uintptr, m uint32, wParam, lParam uintptr) uintptr {
	switch m {
	case wmInput:
		onRawInput(lParam)
	case wmSetKeyboard:
		applyKeyboard(hwnd, wParam != 0)
		return 0
	case wmSize:
		if web != nil {
			web.Resize()
		}
		return 0
	case wmMove:
		if web != nil {
			web.NotifyParentWindowPositionChanged()
		}
	case wmActivate:
		// ウィンドウが前に来たら、ページ側でキー操作を受け取れるようにする
		if wParam&0xffff != 0 && web != nil && webReady {
			web.Focus()
		}
	case wmGetMinMaxInfo:
		// lParam は Windows が渡す MINMAXINFO の場所（go vet に引っかからない形で読み替える）
		mm := *(**minMaxInfo)(unsafe.Pointer(&lParam))
		mm.minTrackSize = point{webMinW, webMinH}
		return 0
	case wmDestroy:
		if webReady {
			pPostQuitMessage.Call(0)
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(m), wParam, lParam)
	return r
}

// 設定ページを表示する大きなウィンドウを開き、閉じられるまで動かす。
// WebView2 が使えなければ何も表示せずに false を返す。
func runWebViewWindow(hInst uintptr) bool {
	ver, err := webviewloader.GetInstalledVersion()
	if err != nil || ver == "" {
		log.Printf("WebView2 が見つかりません（%v）。ブラウザで開く方式にします。", err)
		return false
	}
	log.Printf("WebView2 %s", ver)

	arrow, _, _ := pLoadCursorW.Call(0, idcArrow)
	bg, _, _ := pCreateSolidBrush.Call(uintptr(webBgColor[0]) | uintptr(webBgColor[1])<<8 | uintptr(webBgColor[2])<<16) // BGR
	className := utf16(webWndClass)
	wc := wndClassEx{lpfnWndProc: syscall.NewCallback(webWndProc), hInstance: hInst, hIcon: appIcon(hInst, false), hCursor: arrow, hbrBackground: bg, lpszClassName: className, hIconSm: appIcon(hInst, true)}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	// 大きさ：初期値を画面の作業領域（タスクバーを除いた範囲）に収め、中央に置く
	var work rect
	pSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&work)), 0)
	rc := rect{0, 0, int32(sc(webInitWidth)), int32(sc(webInitH))}
	pAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), wsOverlappedWnd, 0)
	w, h := rc.right-rc.left, rc.bottom-rc.top
	ww, wh := work.right-work.left, work.bottom-work.top
	if ww > 0 && w > ww*95/100 {
		w = ww * 95 / 100
	}
	if wh > 0 && h > wh*95/100 {
		h = wh * 95 / 100
	}
	webMinW, webMinH = int32(sc(720)), int32(sc(520))

	hwnd, _, _ := pCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)), ptr(webWndTitle+" "+version), wsOverlappedWnd,
		uintptr(work.left+(ww-w)/2), uintptr(work.top+(wh-h)/2), uintptr(w), uintptr(h), 0, 0, hInst, 0)
	if hwnd == 0 {
		log.Printf("ウィンドウを作れませんでした")
		return false
	}
	if !registerRawMouse(hwnd) {
		messageBox("マウスの読み取りを開始できませんでした。", mbIconError)
		pDestroyWindow.Call(hwnd)
		return false
	}
	startKeyboardIfWanted(hwnd)
	pShowWindow.Call(hwnd, swShowNormal)
	pUpdateWindow.Call(hwnd)

	// WebView2 の作業用フォルダは設定と同じ場所に置く（exe の隣に作らせない）
	web = edge.NewChromium()
	web.DataPath = filepath.Join(filepath.Dir(theData.path), "WebView2")
	if !web.Embed(hwnd) {
		log.Printf("WebView2 を開始できませんでした。ブラウザで開く方式にします。")
		web = nil
		pDestroyWindow.Call(hwnd)
		return false
	}
	webReady = true

	if st, err := web.GetSettings(); err == nil {
		st.PutAreDefaultContextMenusEnabled(false)    // 右クリックメニュー
		st.PutAreDevToolsEnabled(false)               // 開発者ツール
		st.PutIsZoomControlEnabled(false)             // Ctrl+ホイールでの拡大縮小
		st.PutIsPinchZoomEnabled(false)               // タッチパッドでの拡大縮小
		st.PutIsSwipeNavigationEnabled(false)         // スワイプで「戻る」
		st.PutIsStatusBarEnabled(false)               // 左下のリンク表示
		st.PutAreBrowserAcceleratorKeysEnabled(false) // F5・Ctrl+F などブラウザ用のキー（コピー・貼り付けは使える）
	}
	if c2 := web.GetController().GetICoreWebView2Controller2(); c2 != nil {
		c2.PutDefaultBackgroundColor(edge.COREWEBVIEW2_COLOR{A: 255, R: webBgColor[0], G: webBgColor[1], B: webBgColor[2]})
	}
	web.Init("window.blocktuberInApp = true;") // ページ側で「アプリの中で表示中」と分かるように
	web.Resize()
	web.Navigate(baseURL + "/")
	web.Focus()

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return true
}
