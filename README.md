# Gauntlet Slayer Edition 日本語化パッチ

PC 版「[Gauntlet™ Slayer Edition](https://store.steampowered.com/app/258970/Gauntlet_Slayer_Edition/)」（Steam 版）のメニュー・アイテム名・説明・会話などを日本語で表示できるようにする非公式パッチです。

## 使い方

1. [Releases](../../releases) から `GauntletJP_v1.0.zip` などの zip をダウンロードして展開
2. `GauntletJP.exe` をダブルクリック
3. 「日本語化が完了しました！」と出たらゲームを起動

- Steam のインストール先は自動で探します。見つからない場合は Gauntlet のフォルダを `GauntletJP.exe` にドラッグ＆ドロップしてください。
- 書き込みに失敗する場合は、右クリック →「管理者として実行」。
- 初回は Windows SmartScreen の警告が出ることがあります（「詳細情報」→「実行」）。

### 元に戻す

もう一度 `GauntletJP.exe` を実行し、「英語版に戻しますか？」で `y` を入力します。
元のファイルは `ゲームフォルダ\contents\jp_backup` に保存されています。

Steam の「整合性を確認」やアップデートで英語に戻った場合は、もう一度実行してください。

## しくみ

- ゲームには PS4 アジア版の公式日本語訳が元から収録されていますが、PC 版では選択できず、フォントにも日本語の文字がありません。
- このパッチは、お使いの PC にあるゲームファイルを読み込み、その場で
  - テキスト（`contents/dd5d5b00fde9b0fb`）の既定言語を日本語訳に切り替え（未訳 28 件は独自に補訳）
  - フォント（`contents/bc1322b850aa1afd` の `fonts/default`）に日本語の文字 約 3,350 字（JIS 第 1 水準漢字・かな・記号）を追加
  
  した新しいファイルを書き出します。
- **ゲームのデータはこのリポジトリにも配布ファイルにも含まれていません。**

## ビルド

リリース（タグ）を作成すると GitHub Actions が自動でビルドし、zip を Releases に添付します（`.github/workflows/release.yml`）。

手元でビルドする場合（Python 3 + numpy / scipy / pillow、Go 1.21 以降、Noto Serif CJK JP SemiBold が必要）:

```
python tools/gen_font.py NotoSerifCJK-SemiBold.ttc data/charset_extra.txt data
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o GauntletJP.exe .
```

| ファイル | 内容 |
|---|---|
| `main.go` | パッチャー本体（Bitsquid バンドルの展開・再構築、フォント・テキストの書き換え） |
| `tools/gen_font.py` | 日本語グリフの SDF アトラス生成（`data/jp_alpha.zlib`, `data/jp_glyphs.bin` を出力） |
| `data/charset_extra.txt` | JIS 第 1 水準以外で追加する文字（訳文で使われる第 2 水準漢字など）。JIS 第 1 水準漢字・かな・記号は gen_font.py 内で生成（計 3,347 字） |
| `data/missing_ja.json` | 未訳だった 28 件の補訳 |
| `package/README.txt` | 配布 zip に同梱する説明書 |

## 注意

- 非公式パッチです。自己責任でご利用ください。
- 日本語訳は元々 PS4 版用のため、一部に PlayStation 向けの表現が残ります。
- ゲーム内に言語選択はありません。パッチ適用中は常に日本語表示になります。

## ライセンス

- ソースコード: MIT License（`LICENSE`）
- 生成される日本語グリフ（`data/jp_alpha.zlib`, `data/jp_glyphs.bin`）: Noto Serif CJK JP 由来、SIL Open Font License 1.1（`data/LICENSE_OFL.txt`）
- Gauntlet は Warner Bros. Entertainment Inc. の商標です。本パッチは Warner Bros. および Arrowhead Game Studios とは無関係です。
