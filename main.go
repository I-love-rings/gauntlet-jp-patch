// Gauntlet Slayer Edition 日本語化パッチャー
// 元のゲームファイルを読み込み、その場で日本語化した bundle を生成する。
// 同梱データ: 日本語グリフ (Noto Serif CJK JP 由来, SIL OFL 1.1) と未訳 28 件の補訳のみ。
package main

import (
	"bufio"
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed data/jp_alpha.zlib
var jpAlphaZ []byte

//go:embed data/jp_glyphs.bin
var jpGlyphs []byte

//go:embed data/missing_ja.json
var missingJSON []byte

const (
	fontBundle    = "bc1322b850aa1afd"
	stringsBundle = "dd5d5b00fde9b0fb"
	fontName      = 0x57173efb87f4b962
	texSize       = 4096
	origGlyphs    = 432
	langJA        = 0x200
)

var (
	typeFont    = murmur64([]byte("font"))
	typeTexture = murmur64([]byte("texture"))
	typeStrings = murmur64([]byte("strings"))
)

func murmur64(key []byte) uint64 {
	const m = 0xc6a4a7935bd1e995
	const r = 47
	h := uint64(len(key)) * m
	n := len(key) / 8
	for i := 0; i < n; i++ {
		k := binary.LittleEndian.Uint64(key[i*8:])
		k *= m
		k ^= k >> r
		k *= m
		h ^= k
		h *= m
	}
	rem := key[n*8:]
	if len(rem) > 0 {
		for i, b := range rem {
			h ^= uint64(b) << (8 * uint(i))
		}
		h *= m
	}
	h ^= h >> r
	h *= m
	h ^= h >> r
	return h
}

// ---------------- bundle ----------------

type variant struct {
	lang, streamSize uint32
	data             []byte
}

type resource struct {
	typ, name  uint64
	streamOff  uint32
	variants   []variant
}

type bundle struct {
	version uint32
	props   []byte
	res     []*resource
}

func readBundle(path string) (*bundle, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(raw) < 12 {
		return nil, errors.New("ファイルが小さすぎます")
	}
	ver := binary.LittleEndian.Uint32(raw[0:])
	usize := binary.LittleEndian.Uint32(raw[4:])
	if ver != 0xf0000004 {
		return nil, fmt.Errorf("未対応のバンドル形式です (%08x)", ver)
	}
	var out bytes.Buffer
	p := 12
	for p+4 <= len(raw) {
		cs := int(binary.LittleEndian.Uint32(raw[p:]))
		p += 4
		if p+cs > len(raw) {
			return nil, errors.New("バンドルが壊れています")
		}
		c := raw[p : p+cs]
		p += cs
		if cs == 0x10000 {
			out.Write(c)
		} else {
			zr, err := zlib.NewReader(bytes.NewReader(c))
			if err != nil {
				return nil, err
			}
			if _, err := io.Copy(&out, zr); err != nil {
				return nil, err
			}
			zr.Close()
		}
	}
	d := out.Bytes()
	if len(d) < int(usize) {
		return nil, errors.New("展開サイズが不正です")
	}
	d = d[:usize]
	b := &bundle{version: ver}
	n := int(binary.LittleEndian.Uint32(d[0:]))
	b.props = append([]byte(nil), d[4:260]...)
	q := 260 + n*16
	for i := 0; i < n; i++ {
		r := &resource{}
		r.typ = binary.LittleEndian.Uint64(d[q:])
		r.name = binary.LittleEndian.Uint64(d[q+8:])
		nv := int(binary.LittleEndian.Uint32(d[q+16:]))
		r.streamOff = binary.LittleEndian.Uint32(d[q+20:])
		q += 24
		type vh struct{ lang, size, ss uint32 }
		hs := make([]vh, nv)
		for j := 0; j < nv; j++ {
			hs[j] = vh{binary.LittleEndian.Uint32(d[q:]), binary.LittleEndian.Uint32(d[q+4:]), binary.LittleEndian.Uint32(d[q+8:])}
			q += 12
		}
		for j := 0; j < nv; j++ {
			sz := int(hs[j].size)
			r.variants = append(r.variants, variant{hs[j].lang, hs[j].ss, append([]byte(nil), d[q:q+sz]...)})
			q += sz
		}
		b.res = append(b.res, r)
	}
	return b, nil
}

func (b *bundle) serialize() []byte {
	var o bytes.Buffer
	w := func(v interface{}) { binary.Write(&o, binary.LittleEndian, v) }
	w(uint32(len(b.res)))
	o.Write(b.props)
	for _, r := range b.res {
		w(r.typ)
		w(r.name)
	}
	for _, r := range b.res {
		w(r.typ)
		w(r.name)
		w(uint32(len(r.variants)))
		w(r.streamOff)
		for _, v := range r.variants {
			w(v.lang)
			w(uint32(len(v.data)))
			w(v.streamSize)
		}
		for _, v := range r.variants {
			o.Write(v.data)
		}
	}
	return o.Bytes()
}

func compressBundle(ver uint32, data []byte) []byte {
	var o bytes.Buffer
	binary.Write(&o, binary.LittleEndian, ver)
	binary.Write(&o, binary.LittleEndian, uint32(len(data)))
	binary.Write(&o, binary.LittleEndian, uint32(0))
	for i := 0; i < len(data); i += 0x10000 {
		chunk := make([]byte, 0x10000)
		copy(chunk, data[i:])
		var c bytes.Buffer
		zw, _ := zlib.NewWriterLevel(&c, 6)
		zw.Write(chunk)
		zw.Close()
		if c.Len() >= 0x10000 {
			binary.Write(&o, binary.LittleEndian, uint32(0x10000))
			o.Write(chunk)
		} else {
			binary.Write(&o, binary.LittleEndian, uint32(c.Len()))
			o.Write(c.Bytes())
		}
	}
	return o.Bytes()
}

func (b *bundle) find(typ, name uint64) *resource {
	for _, r := range b.res {
		if r.typ == typ && (name == 0 || r.name == name) {
			return r
		}
	}
	return nil
}

// ---------------- font ----------------

var errAlreadyPatched = errors.New("already patched")

func patchFont(orig []byte) ([]byte, error) {
	if len(orig) < 64 {
		return nil, errors.New("フォントデータが不正です")
	}
	n := int(binary.LittleEndian.Uint32(orig[24:]))
	n2 := int(binary.LittleEndian.Uint32(orig[60:]))
	if n != n2 {
		return nil, errors.New("フォントデータの形式が想定外です")
	}
	if n != origGlyphs {
		if n == origGlyphs+len(jpGlyphs)/32 {
			return nil, errAlreadyPatched
		}
		return nil, fmt.Errorf("フォントの文字数が想定外です (%d)", n)
	}
	total := uint32(n + len(jpGlyphs)/32)
	var o bytes.Buffer
	o.Write(orig[0:16])
	binary.Write(&o, binary.LittleEndian, float32(1.0/texSize))
	binary.Write(&o, binary.LittleEndian, float32(1.0/texSize))
	binary.Write(&o, binary.LittleEndian, total)
	o.Write(orig[28:60])
	binary.Write(&o, binary.LittleEndian, total)
	o.Write(orig[64 : 64+n*32])
	o.Write(jpGlyphs)
	o.Write(orig[64+n*32:])
	return o.Bytes(), nil
}

// ---------------- texture ----------------

func origAlpha(dds []byte) ([]byte, []byte, error) {
	if len(dds) < 128 || string(dds[0:4]) != "DDS " {
		return nil, nil, errors.New("フォントテクスチャが DDS ではありません")
	}
	h := int(binary.LittleEndian.Uint32(dds[12:]))
	w := int(binary.LittleEndian.Uint32(dds[16:]))
	pfFlags := binary.LittleEndian.Uint32(dds[80:])
	bits := binary.LittleEndian.Uint32(dds[88:])
	if w != 1024 || h != 1024 || pfFlags&4 != 0 || bits != 32 {
		return nil, nil, errors.New("フォントテクスチャの形式が想定外です")
	}
	px := dds[128 : 128+w*h*4]
	a := make([]byte, w*h)
	for i := 0; i < w*h; i++ {
		a[i] = px[i*4+3]
	}
	return a, dds[len(dds)-4:], nil
}

func encodeDXT5(alpha []float32, w, h int) []byte {
	bw, bh := (w+3)/4, (h+3)/4
	out := make([]byte, bw*bh*16)
	var blk [16]int
	for by := 0; by < bh; by++ {
		for bx := 0; bx < bw; bx++ {
			mx, mn := 0, 255
			for j := 0; j < 4; j++ {
				for i := 0; i < 4; i++ {
					x, y := bx*4+i, by*4+j
					if x >= w {
						x = w - 1
					}
					if y >= h {
						y = h - 1
					}
					v := int(math.RoundToEven(float64(alpha[y*w+x])))
					if v < 0 {
						v = 0
					} else if v > 255 {
						v = 255
					}
					blk[j*4+i] = v
					if v > mx {
						mx = v
					}
					if v < mn {
						mn = v
					}
				}
			}
			o := out[(by*bw+bx)*16:]
			o[0], o[1] = byte(mx), byte(mn)
			var bitsv uint64
			if mx != mn {
				rng := float64(mx - mn)
				for k := 0; k < 16; k++ {
					t := int(math.RoundToEven(float64(mx-blk[k]) * 7.0 / rng))
					idx := t + 1
					if t == 0 {
						idx = 0
					} else if t == 7 {
						idx = 1
					}
					bitsv |= uint64(idx) << (3 * uint(k))
				}
			}
			for k := 0; k < 6; k++ {
				o[2+k] = byte(bitsv >> (8 * uint(k)))
			}
			o[8], o[9], o[10], o[11] = 0xff, 0xff, 0xff, 0xff
		}
	}
	return out
}

func buildTexture(latin []byte, trailer []byte) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(jpAlphaZ))
	if err != nil {
		return nil, err
	}
	jp, err := io.ReadAll(zr)
	if err != nil || len(jp) != texSize*texSize {
		return nil, errors.New("同梱フォントデータが壊れています")
	}
	cur := make([]float32, texSize*texSize)
	for i, v := range jp {
		cur[i] = float32(v)
	}
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			cur[y*texSize+x] = float32(latin[y*1024+x])
		}
	}
	var mips [][]byte
	w, h := texSize, texSize
	for {
		mips = append(mips, encodeDXT5(cur, w, h))
		if w == 1 && h == 1 {
			break
		}
		w2, h2 := max(1, w/2), max(1, h/2)
		nx := make([]float32, w2*h2)
		for y := 0; y < h2; y++ {
			for x := 0; x < w2; x++ {
				nx[y*w2+x] = (cur[(2*y)*w+2*x] + cur[(2*y)*w+2*x+1] + cur[(2*y+1)*w+2*x] + cur[(2*y+1)*w+2*x+1]) / 4
			}
		}
		// round each level like the reference builder
		for i := range nx {
			v := float32(math.RoundToEven(float64(nx[i])))
			nx[i] = v
		}
		cur, w, h = nx, w2, h2
	}
	var o bytes.Buffer
	hdr := make([]byte, 128)
	copy(hdr, "DDS ")
	le := binary.LittleEndian
	le.PutUint32(hdr[4:], 124)
	le.PutUint32(hdr[8:], 0x000A1007)
	le.PutUint32(hdr[12:], texSize)
	le.PutUint32(hdr[16:], texSize)
	le.PutUint32(hdr[20:], texSize/4*texSize/4*16)
	le.PutUint32(hdr[28:], uint32(len(mips)))
	le.PutUint32(hdr[76:], 32)
	le.PutUint32(hdr[80:], 4)
	copy(hdr[84:], "DXT5")
	le.PutUint32(hdr[108:], 0x401008)
	o.Write(hdr)
	for _, m := range mips {
		o.Write(m)
	}
	o.Write(trailer)
	return o.Bytes(), nil
}

// ---------------- strings ----------------

func loadStrings(b []byte) (uint32, map[uint32][]byte) {
	magic := binary.LittleEndian.Uint32(b[0:])
	n := int(binary.LittleEndian.Uint32(b[4:]))
	m := make(map[uint32][]byte, n)
	for i := 0; i < n; i++ {
		h := binary.LittleEndian.Uint32(b[8+i*8:])
		off := int(binary.LittleEndian.Uint32(b[12+i*8:]))
		end := bytes.IndexByte(b[off:], 0)
		m[h] = append([]byte(nil), b[off:off+end]...)
	}
	return magic, m
}

func buildStrings(magic uint32, t map[uint32][]byte) []byte {
	keys := make([]uint32, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	var head, body bytes.Buffer
	binary.Write(&head, binary.LittleEndian, magic)
	binary.Write(&head, binary.LittleEndian, uint32(len(keys)))
	base := 8 + 8*len(keys)
	for _, k := range keys {
		binary.Write(&head, binary.LittleEndian, k)
		binary.Write(&head, binary.LittleEndian, uint32(base+body.Len()))
		body.Write(t[k])
		body.WriteByte(0)
	}
	return append(head.Bytes(), body.Bytes()...)
}

func patchStrings(b *bundle) error {
	r := b.find(typeStrings, 0)
	if r == nil {
		return errors.New("テキストデータが見つかりません")
	}
	var en, ja []byte
	for _, v := range r.variants {
		if v.lang == 0 {
			en = v.data
		}
		if v.lang == langJA {
			ja = v.data
		}
	}
	if en == nil || ja == nil {
		return errors.New("日本語テキストが見つかりません")
	}
	magic, enT := loadStrings(en)
	_, jaT := loadStrings(ja)
	var missing map[string]string
	if err := json.Unmarshal(missingJSON, &missing); err != nil {
		return err
	}
	for k, s := range missing {
		h, _ := strconv.ParseUint(k, 16, 32)
		jaT[uint32(h)] = []byte(s)
	}
	for k, s := range enT {
		if _, ok := jaT[k]; !ok {
			jaT[k] = s
		}
	}
	nb := buildStrings(magic, jaT)
	for i := range r.variants {
		if r.variants[i].lang == 0 || r.variants[i].lang == langJA {
			r.variants[i].data = nb
		}
	}
	return nil
}

// ---------------- game folder ----------------

func isGameDir(d string) bool {
	_, err := os.Stat(filepath.Join(d, "contents", fontBundle))
	_, err2 := os.Stat(filepath.Join(d, "contents", stringsBundle))
	return err == nil && err2 == nil
}

func findGame() string {
	var cands []string
	if len(os.Args) > 1 {
		a := strings.Trim(os.Args[1], "\"")
		cands = append(cands, a, filepath.Dir(a))
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		cands = append(cands, d, filepath.Dir(d), filepath.Join(d, "Gauntlet"))
	}
	var libs []string
	for _, key := range []string{`HKCU\Software\Valve\Steam`, `HKLM\SOFTWARE\WOW6432Node\Valve\Steam`} {
		out, err := exec.Command("reg", "query", key).Output()
		if err != nil {
			continue
		}
		re := regexp.MustCompile(`(?i)(SteamPath|InstallPath)\s+REG_SZ\s+(.+)`)
		for _, m := range re.FindAllStringSubmatch(string(out), -1) {
			libs = append(libs, strings.TrimSpace(m[2]))
		}
	}
	libs = append(libs, `C:\Program Files (x86)\Steam`, `C:\Program Files\Steam`)
	re := regexp.MustCompile(`"path"\s+"([^"]+)"`)
	for _, s := range append([]string(nil), libs...) {
		if b, err := os.ReadFile(filepath.Join(s, "steamapps", "libraryfolders.vdf")); err == nil {
			for _, m := range re.FindAllStringSubmatch(string(b), -1) {
				libs = append(libs, strings.ReplaceAll(m[1], `\\`, `\`))
			}
		}
	}
	for _, l := range libs {
		cands = append(cands, filepath.Join(l, "steamapps", "common", "Gauntlet"))
	}
	for _, c := range cands {
		if c != "" && isGameDir(c) {
			return c
		}
	}
	return ""
}

// ---------------- main ----------------

var in = bufio.NewReader(os.Stdin)

func pause() {
	fmt.Print("\nEnter キーで終了します...")
	in.ReadString('\n')
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return writeFile(dst, b)
}

func writeFile(p string, b []byte) error {
	os.Chmod(p, 0644) // 読み取り専用属性を外す
	return os.WriteFile(p, b, 0644)
}

func main() {
	setupConsole()
	fmt.Println("=== Gauntlet Slayer Edition 日本語化パッチ ===")
	game := findGame()
	if game == "" {
		fmt.Println("ゲームフォルダが見つかりませんでした。")
		fmt.Println("Gauntlet のフォルダをこの exe にドラッグ＆ドロップするか、exe を Gauntlet フォルダに置いて実行してください。")
		pause()
		os.Exit(1)
	}
	fmt.Println("ゲームフォルダ:", game)
	contents := filepath.Join(game, "contents")
	backup := filepath.Join(contents, "jp_backup")
	fontPath := filepath.Join(contents, fontBundle)
	strPath := filepath.Join(contents, stringsBundle)

	fb, err := readBundle(fontPath)
	if err != nil {
		fail("フォントの読み込みに失敗しました: ", err)
	}
	fr := fb.find(typeFont, fontName)
	tr := fb.find(typeTexture, fontName)
	if fr == nil || tr == nil {
		fail("フォントが見つかりません", nil)
	}
	newFont, err := patchFont(fr.variants[0].data)
	if err == errAlreadyPatched {
		fmt.Println("\nこのゲームはすでに日本語化されています。")
		if _, e := os.Stat(filepath.Join(backup, fontBundle)); e == nil {
			fmt.Print("英語版に戻しますか？ (y/N): ")
			s, _ := in.ReadString('\n')
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "y") {
				for _, f := range []string{fontBundle, stringsBundle} {
					if err := copyFile(filepath.Join(backup, f), filepath.Join(contents, f)); err != nil {
						fail("復元に失敗しました: ", err)
					}
				}
				fmt.Println("英語版に戻しました。")
			}
		}
		pause()
		return
	}
	if err != nil {
		fail("", err)
	}
	fmt.Println("フォントを作成しています...")
	latin, trailer, err := origAlpha(tr.variants[0].data)
	if err != nil {
		fail("", err)
	}
	tex, err := buildTexture(latin, trailer)
	if err != nil {
		fail("", err)
	}
	fr.variants[0].data = newFont
	tr.variants[0].data = tex

	fmt.Println("テキストを日本語に切り替えています...")
	sb, err := readBundle(strPath)
	if err != nil {
		fail("テキストの読み込みに失敗しました: ", err)
	}
	if err := patchStrings(sb); err != nil {
		fail("", err)
	}
	fontOut := compressBundle(fb.version, fb.serialize())
	strOut := compressBundle(sb.version, sb.serialize())

	if err := os.MkdirAll(backup, 0755); err != nil {
		fail("バックアップを作成できません（管理者として実行してください）: ", err)
	}
	for _, f := range []string{fontBundle, stringsBundle} {
		if err := copyFile(filepath.Join(contents, f), filepath.Join(backup, f)); err != nil {
			fail("バックアップに失敗しました: ", err)
		}
	}
	if err := writeFile(fontPath, fontOut); err != nil {
		fail("書き込みに失敗しました（管理者として実行してください）: ", err)
	}
	if err := writeFile(strPath, strOut); err != nil {
		fail("書き込みに失敗しました: ", err)
	}
	fmt.Println("\n日本語化が完了しました！ゲームを起動してください。")
	fmt.Println("（元に戻すときは、もう一度この exe を実行してください）")
	pause()
}

func fail(msg string, err error) {
	if err != nil {
		fmt.Println("エラー:", msg+err.Error())
	} else {
		fmt.Println("エラー:", msg)
	}
	fmt.Println("ゲームのファイルは変更していません。")
	pause()
	os.Exit(1)
}
