# khsier

## 仕様と設計

`khsier` は stdin を stdout に byte-for-byte で渡し、stream boundary を既定では stderr、`--events-fd` 指定時は専用 FD の JSONL で観測する小さなツールです。公開仕様は [khsier の仕様](docs/SPEC.md) を正とし、README は英語の利用者向けの使い方と注意点を扱います。

- stream mode の stdout は元のストリームを渡すデータパス専用とし、event や診断を混ぜません。`--describe` は独立した terminal mode として stdout に説明 JSON を出力し、stdin や lifecycle event 出力には触れません。
- lifecycle event は既定では stderr、`--events-fd` 指定時は専用 FD の JSONL に同期出力します。起動時の診断は常に stderr に出すため、既定の stderr は無条件に JSONL 専用ではありません。stream 処理中の診断は追加しません。
- event は synchronous に書き込み、公開されている順序と失敗時の挙動を維持します。
- 本体機能を増やす前に Unix pipe による composition を優先し、core を汎用 event processor / workflow engine 化しません。
- hook、通知、LED、metrics などの side effect は外部ツールに委ねます。
- lifecycle event は stream lifecycle 上の意味がある場合に限って追加します。
- read-ahead や追加 buffering を導入せず、stdout backpressure と idle の関係を維持します。

## 実装と検証

- Go のビルドタグはファイルの先頭に置き、各ファイルの責務は `package` 宣言の直後に短く書きます。パッケージ全体の説明は宣言の直前に置きます。複雑な制御、並行処理、OS 固有の処理、終了コードなどには、その処理が必要な理由を書きます。
- 差分は `git diff --check` で確認します。Go の変更は `scripts/check.sh`、並行処理に関係する変更は `go test -race ./...` でも確認します。Go の変更があるブランチでは、終了時に hook も `scripts/check.sh` を実行します。OS 固有の変更は、対象の OS でテストするかクロスコンパイルし、どちらを行ったかを報告に書きます。
- PR では、最新コミットの CI（Ubuntu・macOS・Windows の Test、Race、Synctest、Cross-build）を確認します。未実行・保留・失敗は成功に含めません。

## エージェント設定

仕事の進め方などの共通の指示、サブエージェントの役割、スキル、終了時の hook の本体は [sbx-kits](https://github.com/zaubermaerchen/sbx-kits) の `agent-config` で管理します。このリポジトリには複製を置かず、khsier だけの決まりをこのファイルに、レビューで重視する点を `REVIEW.md` に書きます。
