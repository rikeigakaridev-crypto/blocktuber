// BlockTuber 補助アプリ：共通部分
//
//   - 設定ページ（/）と OBS 用の表示ページ（/view）を配信する
//   - 設定ページで変えた内容を保存し、表示ページへリアルタイムで中継する
//   - マウスの「移動量」とカーソルの表示状態を表示ページへ送る（キーボードは読まない）
//
// 通信は PC 内（127.0.0.1）だけ。他のサイトからの接続は受け付けない。
package main

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	port       = "39391"
	listenAddr = "127.0.0.1:" + port
	baseURL    = "http://127.0.0.1:" + port
	viewURL    = baseURL + "/view"
	wsGUID     = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	maxMsg     = 2 << 20 // 受け付ける設定データの上限（2MB）
)

//go:embed web/index.html
var indexHTML []byte

// このツールと、exe に含まれる外部ライブラリのライセンス文（設定ページの「ライセンス」から表示）
//
//go:embed licenses.txt
var licensesText []byte

// 設定ページのタブのアイコン（cmd/makeicon で作成）
//
//go:embed icon.ico
var iconICO []byte

// 追加機能のための入り口（公開版では何も登録されない）。別ファイルの init() から設定する。
var (
	extJS                []byte                    // /ext.js として配るスクリプト（設定ページ・表示ページが読み込む）
	extStart             func(h *hub)              // サーバー起動後に1回
	extCfg               func(cfg json.RawMessage) // 設定が保存されるたび（起動時、保存済みの設定があればそれでも1回）
	extMessage           func(data []byte)         // 設定ページからの {"t":"x",...}
	extSettingsConnected func(c *client)           // 設定ページがつながったとき
)

// バージョン。リリース用のビルドでは -ldflags "-X main.version=v0.1.0" のように埋め込む。
var version = "dev" // 設定ページでは「開発版」（言語ファイルの ver.dev）と表示する

// 自分自身のページ以外からのアクセスは断る（DNS リバインディング対策も兼ねて Host も見る）
func sameOrigin(r *http.Request) bool {
	host := r.Host
	if host != "127.0.0.1:"+port && host != "localhost:"+port {
		return false
	}
	o := r.Header.Get("Origin")
	return o == "" || o == "http://127.0.0.1:"+port || o == "http://localhost:"+port
}

// ---------------------------------------------------------------------
// 設定の保存
// ---------------------------------------------------------------------

type store struct {
	mu    sync.Mutex
	path  string
	state []byte // {"cfg":{...},"skin":"data:..."}
	timer *time.Timer
}

func newStore() *store {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	s := &store{path: filepath.Join(dir, "BlockTuber", "settings.json")}
	if b, err := os.ReadFile(s.path); err == nil && json.Valid(b) {
		s.state = bytes.TrimSpace(b) // 末尾の改行などがあると、表示ページへ送るときに JSON が壊れるため
	}
	return s
}

func (s *store) get() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// 新しい設定を受け取る。保存は少しまとめてから行う。
func (s *store) set(b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = b
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timer = time.AfterFunc(500*time.Millisecond, s.flush)
}

func (s *store) flush() {
	s.mu.Lock()
	b := s.state
	s.mu.Unlock()
	if b == nil {
		return
	}
	os.MkdirAll(filepath.Dir(s.path), 0o755)
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err == nil {
		os.Rename(tmp, s.path)
	}
}

// ---------------------------------------------------------------------
// WebSocket（標準ライブラリだけで最小限）
// ---------------------------------------------------------------------

type client struct {
	conn net.Conn
	role string // "view"（OBS の表示ページ）| "settings"（設定ページ）
	mu   sync.Mutex
}

func (c *client) send(payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	hdr := []byte{0x81} // FIN + text
	n := len(payload)
	switch {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n < 65536:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		b := make([]byte, 8)
		binary.BigEndian.PutUint64(b, uint64(n))
		hdr = append(append(hdr, 127), b...)
	}
	c.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.conn.Write(append(hdr, payload...)); err != nil {
		return err
	}
	return nil
}

// 1つのメッセージを読む（分割フレームにも対応）。ping/pong は読み捨てる。
func readMessage(r *bufio.Reader) (op byte, data []byte, err error) {
	var msgOp byte
	for {
		head := make([]byte, 2)
		if _, err = io.ReadFull(r, head); err != nil {
			return
		}
		fin := head[0]&0x80 != 0
		fop := head[0] & 0x0f
		n := uint64(head[1] & 0x7f)
		masked := head[1]&0x80 != 0
		if n == 126 {
			b := make([]byte, 2)
			if _, err = io.ReadFull(r, b); err != nil {
				return
			}
			n = uint64(binary.BigEndian.Uint16(b))
		} else if n == 127 {
			b := make([]byte, 8)
			if _, err = io.ReadFull(r, b); err != nil {
				return
			}
			n = binary.BigEndian.Uint64(b)
		}
		if n > maxMsg || uint64(len(data))+n > maxMsg {
			err = errors.New("message too large")
			return
		}
		var mask [4]byte
		if masked {
			if _, err = io.ReadFull(r, mask[:]); err != nil {
				return
			}
		}
		buf := make([]byte, n)
		if _, err = io.ReadFull(r, buf); err != nil {
			return
		}
		if masked {
			for i := range buf {
				buf[i] ^= mask[i%4]
			}
		}
		if fop >= 0x8 { // 制御フレーム
			if fop == 0x8 {
				return 0x8, nil, nil
			}
			continue
		}
		if fop != 0 {
			msgOp = fop
		}
		data = append(data, buf...)
		if fin {
			return msgOp, data, nil
		}
	}
}

type hub struct {
	mu      sync.Mutex
	clients map[*client]bool
	store   *store
}

func newHub(s *store) *hub {
	if st := s.get(); len(st) > 0 { // 保存してある設定どおりに、クリックを数えるかどうかを決める
		var m struct {
			Cfg json.RawMessage `json:"cfg"`
		}
		if json.Unmarshal(st, &m) == nil {
			applyCfg(m.Cfg)
		}
	}
	return &hub{clients: map[*client]bool{}, store: s}
}

// ---------------------------------------------------------------------
// クリックで腕を振る：マウスのボタンを押した回数だけを数える
// （設定の「クリックで腕を振る」が ON のときだけ。どこを押したか・何を押したかは読まない）
// ---------------------------------------------------------------------

var (
	clickOn int32 // 設定が無いときは OFF（初期値）。設定で ON にしたときだけ数える

	// キーボードを読む版（-tags keyboard、keys_windows.go）だけで設定される。通常版では false／nil のまま
	keyboardBuild bool
	keyFields     func() string                             // マウスの情報に足して送る項目（`,"k":1` の形）
	setKeyGroups  func(walk, jump bool, crouch string) bool // 読むキーの種類（crouch：しゃがむキー "shift" / "ctrl" / "vk<番号>" / "xb1" / "xb2"、"" = 読まない）。キーボードを読む必要があれば true
	setKeyboard   func(on bool)                             // キーボードの読み取りを始める／止める
	leftClicks    uint32
	rightClicks   uint32
	buttonsHeld   uint32                   // 押し続けているボタン（1 = 左、2 = 右）。押し続けている間、腕を振り続けるため
	stillHeld     func(mask uint32) uint32 // 押し続けている印のうち、本当に今も押されているボタンだけを返す（Windows だけ）
)

// 押し続けている印を、実際のボタンの状態と合わせる（「離した」の知らせが届かなかったときに、振り続けないように）
func checkHeld() {
	if stillHeld == nil {
		return
	}
	for {
		old := atomic.LoadUint32(&buttonsHeld)
		if old == 0 {
			return
		}
		nw := stillHeld(old)
		if nw == old || atomic.CompareAndSwapUint32(&buttonsHeld, old, nw) {
			return
		}
	}
}

// 設定を受け取ったとき：「クリックで腕を振る」の ON／OFF だけを見る
func applyCfg(cfg json.RawMessage) {
	var c struct {
		ClickSwing *bool   `json:"clickSwing"`
		KbdWalk    bool    `json:"kbdWalk"`
		KbdJump    bool    `json:"kbdJump"`
		KbdCrouch  bool    `json:"kbdCrouch"`
		CrouchKey  *string `json:"crouchKey"`
	}
	if len(cfg) == 0 || json.Unmarshal(cfg, &c) != nil {
		return
	}
	v := int32(0)
	if c.ClickSwing != nil && *c.ClickSwing {
		v = 1
	} else {
		atomic.StoreUint32(&buttonsHeld, 0)
	}
	atomic.StoreInt32(&clickOn, v)
	// キーボードを読む版だけ：ON にした種類のキーがあるときだけキーボードを読む
	if setKeyGroups != nil && setKeyboard != nil {
		crouch := ""
		if c.KbdCrouch {
			crouch = "shift" // 初期値（マイクラの初期設定に合わせる）
			if c.CrouchKey != nil && *c.CrouchKey != "" {
				crouch = *c.CrouchKey
			}
		}
		setKeyboard(setKeyGroups(c.KbdWalk, c.KbdJump, crouch))
	}
}

// マウスのボタン（Raw Input の usButtonFlags）：左を押した = 0x0001、離した = 0x0002、右を押した = 0x0004、離した = 0x0008
func countClicks(flags uint16) {
	if atomic.LoadInt32(&clickOn) == 0 {
		return
	}
	if flags&0x0001 != 0 {
		atomic.AddUint32(&leftClicks, 1)
	}
	if flags&0x0004 != 0 {
		atomic.AddUint32(&rightClicks, 1)
	}
	if flags&0x000f == 0 {
		return
	}
	for { // 押し続けているか（押したら印を付け、離したら消す）
		old := atomic.LoadUint32(&buttonsHeld)
		nw := old
		if flags&0x0001 != 0 {
			nw |= 1
		}
		if flags&0x0002 != 0 {
			nw &^= 1
		}
		if flags&0x0004 != 0 {
			nw |= 2
		}
		if flags&0x0008 != 0 {
			nw &^= 2
		}
		if atomic.CompareAndSwapUint32(&buttonsHeld, old, nw) {
			return
		}
	}
}

// 接続数（表示ページ・設定ページ）
func (h *hub) counts() (views, settings int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		if c.role == "view" {
			views++
		} else {
			settings++
		}
	}
	return
}

func (h *hub) broadcast(msg []byte, role string) {
	h.mu.Lock()
	list := make([]*client, 0, len(h.clients))
	for c := range h.clients {
		if role == "" || c.role == role {
			list = append(list, c)
		}
	}
	h.mu.Unlock()
	for _, c := range list {
		if err := c.send(msg); err != nil {
			h.remove(c)
		}
	}
}

func (h *hub) remove(c *client) {
	h.mu.Lock()
	removed := h.clients[c]
	if removed {
		delete(h.clients, c)
		c.conn.Close()
	}
	h.mu.Unlock()
	if removed && c.role == "view" {
		h.sendStatus(nil)
	}
}

// 設定ページへ、OBS（表示ページ）とのつながり具合とバージョンを知らせる：{"t":"st","views":N,"ver":"v0.1.0"}
// to が nil なら全部の設定ページへ、そうでなければその接続だけへ送る。
func (h *hub) sendStatus(to *client) {
	views, _ := h.counts()
	ver, _ := json.Marshal(version)
	msg := []byte(fmt.Sprintf(`{"t":"st","views":%d,"ver":%s,"kbd":%t}`, views, ver, keyboardBuild))
	if to != nil {
		if to.send(msg) != nil {
			h.remove(to)
		}
		return
	}
	h.broadcast(msg, "settings")
}

func (h *hub) readLoop(c *client, r *bufio.Reader) {
	defer h.remove(c)
	for {
		op, data, err := readMessage(r)
		if err != nil || op == 0x8 {
			return
		}
		if c.role != "settings" || op != 0x1 {
			continue
		}
		if extMessage != nil && strings.HasPrefix(string(data), `{"t":"x"`) {
			extMessage(data)
			continue
		}
		// 設定ページからの更新：{"t":"cfg","cfg":{...},"skin":"..."}
		var m struct {
			T    string          `json:"t"`
			Cfg  json.RawMessage `json:"cfg"`
			Skin string          `json:"skin"`
		}
		if json.Unmarshal(data, &m) != nil || m.T != "cfg" || len(m.Cfg) == 0 {
			continue
		}
		state, _ := json.Marshal(map[string]any{"cfg": m.Cfg, "skin": m.Skin})
		h.store.set(state)
		applyCfg(m.Cfg)
		h.broadcast(data, "view")
		if extCfg != nil {
			extCfg(m.Cfg)
		}
	}
}

func (h *hub) handleWS(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || key == "" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "no hijack", http.StatusInternalServerError)
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	resp := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := conn.Write([]byte(resp)); err != nil {
		conn.Close()
		return
	}
	role := "view"
	if r.URL.Query().Get("role") == "settings" {
		role = "settings"
	}
	c := &client{conn: conn, role: role}
	h.mu.Lock()
	h.clients[c] = true
	h.mu.Unlock()
	// 表示ページには、つながった時点の設定をすぐ送る。設定ページには OBS との接続状態を知らせる。
	if role == "view" {
		if st := h.store.get(); st != nil {
			c.send(append(append([]byte(`{"t":"cfg",`), st[1:len(st)-1]...), '}'))
		}
		h.sendStatus(nil)
	} else {
		h.sendStatus(c)
		if extSettingsConnected != nil {
			extSettingsConnected(c)
		}
	}
	go h.readLoop(c, rw.Reader)
}

func (h *hub) handlePage(w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	// 言語：/lang/list（使える言語の一覧）、/lang/<言語>.json（文）、POST /api/lang（言語を選ぶ）
	if strings.HasPrefix(r.URL.Path, "/lang/") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		name := strings.TrimPrefix(r.URL.Path, "/lang/")
		if name == "list" {
			w.Write(langListJSON())
			return
		}
		code := strings.TrimSuffix(name, ".json")
		if code == name || (code != "current" && code != "auto" && !langCodeRe.MatchString(code)) {
			http.NotFound(w, r)
			return
		}
		w.Write(langJSON(code))
		return
	}
	if r.URL.Path == "/api/lang" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
		setLang(string(b), true)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	switch r.URL.Path {
	case "/", "/view":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(indexHTML)
	case "/favicon.ico":
		w.Header().Set("Content-Type", "image/x-icon")
		w.Write(iconICO)
	case "/ext.js":
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(extJS)
	case "/licenses":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(licensesText)
	case "/api/state":
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if st := h.store.get(); st != nil {
			w.Write(st)
		} else {
			w.Write([]byte("{}"))
		}
	default:
		http.NotFound(w, r)
	}
}

// ---------------------------------------------------------------------
// マウス入力の中継
// ---------------------------------------------------------------------

type inputSource interface {
	takeDelta() (int32, int32)
	cursor() (showing bool, x, y float64) // x, y は画面全体に対する 0〜1
}

// 入力を約60回/秒まとめて送る。動きがないときも1秒ごとに状態を送る。
func pump(h *hub, input inputSource) {
	tick := time.NewTicker(16 * time.Millisecond)
	defer tick.Stop()
	lastSent := time.Time{}
	lastShow := false
	var lastL, lastR, lastHeld uint32
	lastKeys := ""
	for range tick.C {
		dx, dy := input.takeDelta()
		show, cx, cy := input.cursor()
		checkHeld()
		lc, rc, held := atomic.LoadUint32(&leftClicks), atomic.LoadUint32(&rightClicks), atomic.LoadUint32(&buttonsHeld)
		keys := ""
		if keyFields != nil {
			keys = keyFields()
		}
		now := time.Now()
		quiet := dx == 0 && dy == 0 && show == lastShow && lc == lastL && rc == lastR && held == lastHeld && keys == lastKeys
		if quiet && (!show || now.Sub(lastSent) < 100*time.Millisecond) && now.Sub(lastSent) < time.Second {
			continue
		}
		cur := 0
		if show {
			cur = 1
		}
		clicks := ""
		if atomic.LoadInt32(&clickOn) != 0 {
			clicks = fmt.Sprintf(`,"lc":%d,"rc":%d,"mb":%d`, lc, rc, held) // クリックの回数（増えた分だけ腕を振る）と、押し続けているボタン
		}
		msg := fmt.Sprintf(`{"t":"m","dx":%d,"dy":%d,"cur":%d,"cx":%.4f,"cy":%.4f%s%s}`, dx, dy, cur, cx, cy, clicks, keys)
		h.broadcast([]byte(msg), "")
		lastSent = now
		lastShow = show
		lastL, lastR, lastHeld = lc, rc, held
		lastKeys = keys
	}
}

// サーバーを起動する。ポートが使えなければエラーを返す。
func startServer(h *hub) error {
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.handleWS)
	mux.HandleFunc("/", h.handlePage)
	go http.Serve(ln, mux)
	if extStart != nil {
		extStart(h)
	}
	if extCfg != nil {
		if st := h.store.get(); st != nil {
			var saved struct {
				Cfg json.RawMessage `json:"cfg"`
			}
			if json.Unmarshal(st, &saved) == nil && len(saved.Cfg) > 0 {
				extCfg(saved.Cfg)
			}
		}
	}
	return nil
}
