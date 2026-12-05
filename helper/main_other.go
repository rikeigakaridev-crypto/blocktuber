//go:build !windows

// Windows 以外：動作確認用。マウスの代わりに、ゆっくり左右に振る動きと
// 「止まる」時間を交互に流す。
package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"time"
)

type fakeInput struct{ start time.Time }

func (f *fakeInput) takeDelta() (int32, int32) {
	t := time.Since(f.start).Seconds()
	if math.Mod(t, 8) > 4 { // 4秒動いて4秒止まる
		return 0, 0
	}
	return int32(math.Round(math.Sin(t*2) * 12)), int32(math.Round(math.Cos(t*3) * 3))
}

func (f *fakeInput) cursor() (bool, float64, float64) { return false, 0.5, 0.5 }

func main() {
	osLangCode = func() string { return strings.SplitN(os.Getenv("LANG"), ".", 2)[0] }
	initLang()
	s := newStore()
	h := newHub(s)
	if err := startServer(h); err != nil {
		fmt.Fprintln(os.Stderr, "listen:", err)
		os.Exit(1)
	}
	fmt.Println("test helper:", baseURL, "settings file:", s.path)
	pump(h, &fakeInput{start: time.Now()})
}
