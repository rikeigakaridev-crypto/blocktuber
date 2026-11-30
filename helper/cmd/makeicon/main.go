// BlockTuber のアイコンを作る（外部ツールなし・Go 標準ライブラリだけ）。
//
//	cd helper && go run ./cmd/makeicon
//
// 作るファイル（helper/ の中）：
//   - icon.png                 確認用の 256×256 画像
//   - icon.ico                 設定ページのタブのアイコン（/favicon.ico で配信）
//   - rsrc_windows_amd64.syso  exe に埋め込むアイコン（Go のビルドが自動で取り込む。リソース番号 1）
//
// 16×16 のドット絵（オリジナル）を各サイズに拡大して描く。色は設定ページと合わせている。
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
)

// . 透明  D 背景（濃い紫）  P ピンク  L 明るいピンク（上面）  S 影のピンク  E 目  M 口
var art = []string{
	"................",
	".DDDDDDDDDDDDDD.",
	".DLLLLLLLLLLLLD.",
	".DLLLLLLLLLLLLD.",
	".DPPPPPPPPPPPSD.",
	".DPPPPPPPPPPPSD.",
	".DPPEEPPPPEEPSD.",
	".DPPEEPPPPEEPSD.",
	".DPPPPPPPPPPPSD.",
	".DPPPPPPPPPPPSD.",
	".DPPPPMMMMPPPSD.",
	".DPPPPPPPPPPPSD.",
	".DSSSSSSSSSSSSD.",
	".DDDDDDDDDDDDDD.",
	"................",
	"................",
}

var palette = map[byte]color.NRGBA{
	'D': {0x17, 0x15, 0x1c, 0xff},
	'P': {0xe0, 0x7a, 0xd8, 0xff},
	'L': {0xf2, 0xa8, 0xec, 0xff},
	'S': {0xb0, 0x52, 0xaa, 0xff},
	'E': {0x1b, 0x10, 0x20, 0xff},
	'M': {0x7a, 0x2e, 0x74, 0xff},
}

var sizes = []int{256, 48, 32, 16}

// size×size の PNG を作る（ドット絵を整数倍で拡大。下に 2 行余白があるので 1 マス下げて中央に置く）
func render(size int) []byte {
	cell := size / 16
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y, row := range art {
		for x := 0; x < len(row); x++ {
			c, ok := palette[row[x]]
			if !ok {
				continue
			}
			for dy := 0; dy < cell; dy++ {
				for dx := 0; dx < cell; dx++ {
					if py := (y+1)*cell + dy; py < size {
						img.SetNRGBA(x*cell+dx, py, c)
					}
				}
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		log.Fatal(err)
	}
	return b.Bytes()
}

func put(b *bytes.Buffer, vs ...any) {
	for _, v := range vs {
		binary.Write(b, binary.LittleEndian, v)
	}
}

func dim(size int) uint8 {
	if size >= 256 {
		return 0 // 256 は 0 と書く決まり
	}
	return uint8(size)
}

// .ico ファイル（各サイズを PNG のまま格納）
func makeICO(imgs [][]byte) []byte {
	var b bytes.Buffer
	put(&b, uint16(0), uint16(1), uint16(len(imgs)))
	off := 6 + 16*len(imgs)
	for i, d := range imgs {
		put(&b, dim(sizes[i]), dim(sizes[i]), uint8(0), uint8(0), uint16(1), uint16(32), uint32(len(d)), uint32(off))
		off += len(d)
	}
	for _, d := range imgs {
		b.Write(d)
	}
	return b.Bytes()
}

// exe に埋め込むリソース（COFF オブジェクト）。RT_ICON（番号 1..n）と RT_GROUP_ICON（番号 1）だけを持つ。
func makeSyso(imgs [][]byte) []byte {
	const (
		rtIcon      = 3
		rtGroupIcon = 14
		lang        = 0x0409
	)
	// グループ（どのサイズの画像がどの番号か）
	var grp bytes.Buffer
	put(&grp, uint16(0), uint16(1), uint16(len(imgs)))
	for i, d := range imgs {
		put(&grp, dim(sizes[i]), dim(sizes[i]), uint8(0), uint8(0), uint16(1), uint16(32), uint32(len(d)), uint16(i+1))
	}
	// 中身の一覧：種類ごとに（番号, データ）
	type item struct {
		id   uint32
		data []byte
	}
	var icons []item
	for i, d := range imgs {
		icons = append(icons, item{uint32(i + 1), d})
	}
	types := []struct {
		typ   uint32
		items []item
	}{
		{rtIcon, icons},
		{rtGroupIcon, []item{{1, grp.Bytes()}}},
	}

	// 並び：ルート → 種類ごとの表 → 番号ごとの表（言語）→ データの見出し → データ本体
	const dirHdr, ent, dataEnt = 16, 8, 16
	n := 0
	for _, t := range types {
		n += len(t.items)
	}
	rootSize := dirHdr + ent*len(types)
	typeOff := make([]int, len(types))
	off := rootSize
	for i, t := range types {
		typeOff[i] = off
		off += dirHdr + ent*len(t.items)
	}
	langOff := off
	off += (dirHdr + ent) * n
	dataEntOff := off
	off += dataEnt * n
	dataOff := make([]int, 0, n)
	for _, t := range types {
		for _, it := range t.items {
			off = (off + 7) &^ 7
			dataOff = append(dataOff, off)
			off += len(it.data)
		}
	}
	total := (off + 7) &^ 7

	sec := make([]byte, total)
	w16 := func(at int, v uint16) { binary.LittleEndian.PutUint16(sec[at:], v) }
	w32 := func(at int, v uint32) { binary.LittleEndian.PutUint32(sec[at:], v) }
	dir := func(at, ids int) { w16(at+14, uint16(ids)) } // 名前なし・番号の項目数だけ

	var relocs []uint32 // データの位置（RVA）を書く場所。リンク時に実際の位置へ直してもらう
	dir(0, len(types))
	k := 0
	for i, t := range types {
		w32(dirHdr+ent*i, t.typ)
		w32(dirHdr+ent*i+4, 0x80000000|uint32(typeOff[i]))
		dir(typeOff[i], len(t.items))
		for j, it := range t.items {
			lo := langOff + (dirHdr+ent)*k
			w32(typeOff[i]+dirHdr+ent*j, it.id)
			w32(typeOff[i]+dirHdr+ent*j+4, 0x80000000|uint32(lo))
			dir(lo, 1)
			de := dataEntOff + dataEnt*k
			w32(lo+dirHdr, lang)
			w32(lo+dirHdr+4, uint32(de))
			w32(de, uint32(dataOff[k]))
			w32(de+4, uint32(len(it.data)))
			relocs = append(relocs, uint32(de))
			copy(sec[dataOff[k]:], it.data)
			k++
		}
	}

	// COFF：ファイルヘッダ（20）＋セクションヘッダ（40）＋データ＋再配置＋シンボル表＋文字列表
	var b bytes.Buffer
	const hdr = 20 + 40
	relocAt := hdr + len(sec)
	symAt := relocAt + 10*len(relocs)
	put(&b, uint16(0x8664), uint16(1), uint32(0), uint32(symAt), uint32(1), uint16(0), uint16(0))
	b.WriteString(".rsrc\x00\x00\x00")
	put(&b, uint32(0), uint32(0), uint32(len(sec)), uint32(hdr), uint32(relocAt), uint32(0), uint16(len(relocs)), uint16(0), uint32(0x40000040))
	b.Write(sec)
	for _, r := range relocs {
		put(&b, r, uint32(0), uint16(3)) // IMAGE_REL_AMD64_ADDR32NB（.rsrc の先頭からの位置）
	}
	b.WriteString(".rsrc\x00\x00\x00")
	put(&b, uint32(0), int16(1), uint16(0), uint8(3), uint8(0)) // セクション 1 を指す静的シンボル
	put(&b, uint32(4))                                          // 文字列表（空）
	return b.Bytes()
}

func main() {
	var imgs [][]byte
	for _, s := range sizes {
		imgs = append(imgs, render(s))
	}
	must := func(err error) {
		if err != nil {
			log.Fatal(err)
		}
	}
	must(os.WriteFile("icon.png", imgs[0], 0o644))
	must(os.WriteFile("icon.ico", makeICO(imgs), 0o644))
	must(os.WriteFile("rsrc_windows_amd64.syso", makeSyso(imgs), 0o644))
}
