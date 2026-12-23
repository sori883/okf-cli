---
name: setup
description: "文書とチケットの管理に使う okf コマンドを go install で導入し、PATH と動作を確認する。"
disable-model-invocation: true
---

# `okf` のセットアップ

利用者が `/okf:setup` を打ったときだけ動く。打ったこと自体が導入の依頼なので、`go install` の前に改めて了解を取らない。

## 手順

### 1. 今の `okf` を調べる

`okf --help` を流し、1 行目が `Read, check, and write Open Knowledge Format v0.3 bundles` で、コマンドの一覧に `log`、`revise`、`deprecate` があるか確かめる（`okf-agent-memory` など同名の別 CLI があるため、名前だけで判断しない）。

そろっていれば導入済み。`okf version` の版を伝え、新しい版にしたいときに流すコマンド（手順 4 の `go install`）を示して終える。

### 2. Go を確かめる

`go version` で Go を確かめる（`go.mod` は Go 1.27 を求めるが、1.21 以降なら、`GOTOOLCHAIN=local` などで自動取得を止めていない限り、足りない版を Go が自動で取得する）。

なければ（または 1.21 未満なら）、Go を勝手に入れず次のどちらかを案内して終える。

- https://go.dev/dl/ から Go を入れてもう一度 `/okf:setup` を打つ
- https://github.com/sori883/okf-cli/releases のバイナリを自分で置く

### 3. 置き場所を確かめる

`go env GOBIN` を調べ、空なら `go env GOPATH` の先頭のディレクトリの下の `bin` を置き場所にする（環境によって違うため決め打ちしない）。

そこに既に `okf`（Windows は `okf.exe`）があれば、その絶対パスで `--help` を流す。出力の 1 行目が手順 1 の文と違えば別の CLI で、`go install` が確認なしに上書きして消してしまう。導入せずにパスを示し、別の CLI を移すか、`GOBIN` で別の置き場所を選ぶかを利用者に決めてもらう。

### 4. `okf` を導入する

`sudo` を使わず次を流す。

```bash
go install github.com/sori883/okf-cli/cmd/okf@latest
```

置き場所の `okf` を絶対パスで呼び、手順 1 と同じ確認をして、`version` で版も確かめる。導入か確認に失敗したら、エラーを伝えて止まる。

### 5. `PATH` を確かめる

`command -v okf` で `PATH` から見つかる `okf` が、手順 3 の置き場所にあるものか確かめる。違うとき、シェルの設定ファイルを勝手に書き換えない。利用者のシェルに合う 1 行を示し、書き足してよいか聞く。よいと言われたら書き足す。

同名の別の `okf` が先に見つかるときは、消したり上書きしたりせず、両方のパスを示し、`PATH` の順番の問題であることを伝える。

### 6. 結果を伝える

版と置き場所を短く伝える。文書やチケットの保存場所は作らない（最初に保存するときに、どこに作るかを聞く）。

- `PATH` から見つかる `okf` が、置き場所にあるものだったとき: 入っているプラグインの使い方を伝える。`okf-knowledge` は「文書を保存して」のように頼めば使え、`okf-ticket` は `/okf-ticket:ticket` と打てば使える。どちらも入っていなければ、使いたい方を入れるよう案内する。
- 設定ファイルに書き足したとき: 導入は済んだので、Claude Code を開き直せば使えると伝える。
- それ以外（書き足しを断られた、別の `okf` が先に見つかる）: 導入は済んだが、`PATH` を直して Claude Code を開き直すまで文書やチケットは扱えないと伝える。
