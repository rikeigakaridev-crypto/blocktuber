// 画面の言語（言語ファイル）
//
//   - 言語ファイルは「キー → 文」の JSON。exe に埋め込んだもの（lang/*.json）と、
//     設定フォルダの lang フォルダ（%AppData%\BlockTuber\lang\*.json）に置いたものを読み込む。
//     ファイル名（拡張子を除く）が言語の名前（例：fr.json → fr）。同じ名前なら、置いたファイルの文で上書きする。
//   - 訳が無い文は日本語（ja）で出す。
//   - 選んだ言語は settings.json とは別のファイル（lang.txt）に覚える（「設定を初期値に戻す」で変わらないように）。
//     空または "auto" なら Windows の言語に合わせる（その言語のファイルが無ければ英語）。
package main

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed lang/*.json
var langFS embed.FS

const (
	baseLang     = "ja"    // 訳が無いときに使う言語
	maxLangBytes = 1 << 20 // 言語ファイル 1 つの大きさの上限（1MB）
)

var (
	langCodeRe = regexp.MustCompile(`^[A-Za-z]{2,3}([_-][A-Za-z0-9]{2,8})*$`)
	langMu     sync.RWMutex
	langChoice string            // 選んだ言語（"" = 自動）
	langDict   map[string]string // 今の言語の文（日本語で足りない分を埋めたもの）
	osLangCode func() string     // Windows の言語（"ja-JP" など）。OS ごとのファイルで設定する
)

// 置いた言語ファイルのフォルダ
func langDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "BlockTuber", "lang")
}

func langChoiceFile() string { return filepath.Join(filepath.Dir(langDir()), "lang.txt") }

// JSON を「キー → 文」として読む。文字列でない値は無視する
func parseLang(b []byte) map[string]string {
	if len(b) > maxLangBytes {
		return nil
	}
	var raw map[string]any
	if json.Unmarshal(b, &raw) != nil {
		return nil
	}
	d := map[string]string{}
	for k, v := range raw {
		if s, ok := v.(string); ok {
			d[k] = s
		}
	}
	return d
}

// 使える言語を全部読む（埋め込み＋置いたファイル。置いたファイルの文が優先）
func loadLangs() map[string]map[string]string {
	all := map[string]map[string]string{}
	merge := func(code string, d map[string]string) {
		if d == nil {
			return
		}
		code = strings.ToLower(code)
		if all[code] == nil {
			all[code] = map[string]string{}
		}
		for k, v := range d {
			all[code][k] = v
		}
	}
	if ents, err := langFS.ReadDir("lang"); err == nil {
		for _, e := range ents {
			if b, err := langFS.ReadFile("lang/" + e.Name()); err == nil {
				merge(strings.TrimSuffix(e.Name(), ".json"), parseLang(b))
			}
		}
	}
	if ents, err := os.ReadDir(langDir()); err == nil {
		for _, e := range ents {
			name := e.Name()
			code := strings.TrimSuffix(name, ".json")
			if e.IsDir() || !strings.EqualFold(filepath.Ext(name), ".json") || !langCodeRe.MatchString(code) {
				continue
			}
			if info, err := e.Info(); err != nil || info.Size() > maxLangBytes {
				continue
			}
			if b, err := os.ReadFile(filepath.Join(langDir(), name)); err == nil {
				merge(code, parseLang(b))
			}
		}
	}
	return all
}

// 選んだ言語（"" や "auto" は Windows の言語）を、実際に使う言語の名前にする
func resolveLang(choice string, all map[string]map[string]string) string {
	choice = strings.ToLower(strings.TrimSpace(choice))
	if choice != "" && choice != "auto" {
		if all[choice] != nil {
			return choice
		}
	}
	if osLangCode != nil {
		sys := strings.ToLower(strings.ReplaceAll(osLangCode(), "_", "-"))
		if all[sys] != nil {
			return sys
		}
		if i := strings.Index(sys, "-"); i > 0 && all[sys[:i]] != nil {
			return sys[:i]
		}
	}
	if all["en"] != nil {
		return "en"
	}
	return baseLang
}

// 言語の文を返す。訳が無い文は、英語（日本語以外のとき）、それも無ければ日本語で埋める
func langWithBase(code string, all map[string]map[string]string) map[string]string {
	d := map[string]string{}
	layers := []string{baseLang}
	if code != baseLang {
		layers = append(layers, "en")
	}
	for _, c := range append(layers, code) {
		for k, v := range all[c] {
			d[k] = v
		}
	}
	d["_code"] = code
	return d
}

// 起動時：覚えている言語を読んで、アプリの文を用意する
func initLang() {
	b, _ := os.ReadFile(langChoiceFile())
	setLang(strings.TrimSpace(string(b)), false)
}

// 言語を選ぶ。save が true なら覚える
func setLang(choice string, save bool) {
	choice = strings.ToLower(strings.TrimSpace(choice))
	if choice != "auto" && choice != "" && !langCodeRe.MatchString(choice) {
		choice = ""
	}
	all := loadLangs()
	d := langWithBase(resolveLang(choice, all), all)
	langMu.Lock()
	langChoice, langDict = choice, d
	langMu.Unlock()
	if save {
		os.MkdirAll(filepath.Dir(langChoiceFile()), 0o755)
		os.WriteFile(langChoiceFile(), []byte(choice), 0o644)
	}
}

// アプリが出す文。{name} を後ろの組（"name", "値", ...）で置き換える
func T(key string, kv ...string) string {
	langMu.RLock()
	s, ok := langDict[key]
	langMu.RUnlock()
	if !ok {
		s = key
	}
	for i := 0; i+1 < len(kv); i += 2 {
		s = strings.ReplaceAll(s, "{"+kv[i]+"}", kv[i+1])
	}
	return s
}

// 設定ページ用：使える言語の一覧と、今選んでいる言語
func langListJSON() []byte {
	all := loadLangs()
	type item struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	list := []item{}
	for code, d := range all {
		name := d["_name"]
		if name == "" {
			name = code
		}
		list = append(list, item{code, name})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Code < list[j].Code })
	langMu.RLock()
	choice := langChoice
	langMu.RUnlock()
	b, _ := json.Marshal(map[string]any{"choice": choice, "auto": resolveLang("", all), "langs": list, "dir": langDir()})
	return b
}

// 設定ページ・表示ページ用：言語の文（code が "current" なら今の言語、"auto" なら Windows の言語）
func langJSON(code string) []byte {
	all := loadLangs()
	code = strings.ToLower(code)
	switch {
	case code == "current":
		langMu.RLock()
		code = langChoice
		langMu.RUnlock()
		code = resolveLang(code, all)
	case code == "auto" || all[code] == nil:
		code = resolveLang(code, all)
	}
	b, _ := json.Marshal(langWithBase(code, all))
	return b
}
