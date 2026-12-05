# 開発者向けメモ

## 構成

```
blocktuber.exe（Go 製、Windows 用、これ1つで動く）
 ├─ ウィンドウ：WebView2 で設定ページを表示（閉じると終了）
 │    WebView2 が無い PC・起動オプション --browser のときは、小さなウィンドウ＋既定のブラウザ
 ├─ Raw Input でマウスの「移動量」だけを読む（キーボードは読まない・フックも使わない）
 ├─ 127.0.0.1:39391 で HTTP + WebSocket サーバー
 │    /           設定ページ（web/index.html を exe に埋め込み）
 │    /view       OBS 用の表示ページ（同じ index.html。パスで切り替え）
 │    /api/state  保存済みの設定（JSON）
 │    /licenses   ライセンス文（licenses.txt を埋め込み）
 │    /lang/list  使える言語の一覧、/lang/<言語>.json 画面の文、POST /api/lang 言語を選ぶ
 │    /ext.js     追加機能用のスクリプト（公開版では空。server.go の ext* を参照）
 │    /ws?role=view|settings
 └─ 設定を %AppData%\BlockTuber\settings.json に保存し、表示ページへ中継
```

| パス | 内容 |
| --- | --- |
| `helper/server.go` | 共通部分：ページ配信、WebSocket（自前実装）、設定の保存と中継、マウス入力の送信 |
| `helper/main_windows.go` | Windows 用：起動処理、Raw Input、二重起動防止、ログ、WebView2 が無いときの小さなウィンドウ |
| `helper/webview_windows.go` | Windows 用：設定ページを表示するウィンドウ（WebView2） |
| `helper/main_other.go` | Windows 以外のテスト用：マウスの代わりに模擬入力を流す |
| `helper/web/index.html` | 設定ページと表示ページ（3D 表示・動き・UI すべて） |
| `helper/i18n.go` | 画面の言語：言語ファイルの読み込み（埋め込み＋`%AppData%\BlockTuber\lang`）、選んだ言語の保存（`lang.txt`）、アプリ本体の文（`T()`） |
| `helper/lang/*.json` | 言語ファイル（`ja.json`・`en.json`）。exe に埋め込む |
| `helper/licenses.txt` | このツールと外部ライブラリのライセンス文 |
| `helper/cmd/makeicon/` | アイコンを作るプログラム（`icon.png`・`icon.ico`・`rsrc_windows_amd64.syso` を出力） |
| `helper/rsrc_windows_amd64.syso` | exe に埋め込むアイコン。Go のビルドが自動で取り込む |
| `tools/overlap-check.mjs` | ちらつき（面の重なり）の回帰テスト |

## 画面の文（言語ファイル）

画面に出る文は、`helper/web/index.html` や Go のファイルに直接書かず、`helper/lang/ja.json` と `en.json` にキーを足して `T("キー")`（HTML に入れるときは `H("キー")`）で取り出してください。`{name}` は値に置き換わります。
言語ファイルは外から置けるので、文は必ず文字として扱います（HTML として入れない）。

## ビルド

```
cd helper
go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=v0.0.0" -o ../dist/blocktuber.exe .
```

Linux / Mac では `go run .` で模擬入力のテスト版が起動します（ブラウザで `http://127.0.0.1:39391/` を開く）。

## アイコン

デザインは `helper/cmd/makeicon/main.go` のドット絵（16×16）です。変えたら次を実行して、出来たファイルをコミットしてください。

```
cd helper
go run ./cmd/makeicon
```

## ちらつきの回帰テスト

3D 表示を変えたら、面の重なりが 0 件であることを確認してください（Playwright を使います）。

```
cd tools
npm install --no-save playwright
PW_CHANNEL=msedge node overlap-check.mjs
SKIN=skins/full_overlay_holes.png PW_CHANNEL=msedge node overlap-check.mjs      # 2層目に穴があるスキン
SKIN=skins/full_overlay_128_fine.png PW_CHANNEL=msedge node overlap-check.mjs   # 128×128（穴あり）
```

## リリース

`v0.1.0` のようなタグを push すると、GitHub Actions（`.github/workflows/build.yml`）が exe をビルドしてリリースを作ります。

```
git tag v0.1.0
git push origin v0.1.0
```

## 外部ライブラリを更新したとき

`helper/licenses.txt` の内容（著作権表示・ライセンス文）が変わっていないか確認してください。
