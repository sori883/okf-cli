---
name: setup
description: "文書とチケットの管理に使う okf コマンドを go install で導入し、PATH と動作を確認する。"
disable-model-invocation: true
---

# `okf` のセットアップ

利用者が `/okf:setup` を打ったときだけ動く。打ったこと自体が導入の依頼なので、`go install` の前に改めて了解を取らない。

## 手順

### 1. 今の `okf` を調べる

`okf --help` を流し、1 行目が `Read, check, and write Open Knowledge Format v0.3 bundles` で、コマンドに `log`、`revise`、`deprecate` があるか確かめる（`okf-agent-memory` など同名の別 CLI があるため、名前だけで判断しない）。

そろっていれば導入済み。`okf version` の版を伝え、更新したければ手順 4 の `go install` コマンドをもう一度流せばよいと案内して終える。

### 2. Go を確かめる

`go version` で Go を確かめる（`go.mod` は Go 1.27 を求めるが、1.21 以降なら、`GOTOOLCHAIN=local` などで止めていない限り、足りない版を Go が自動で取得する）。

なければ（または 1.21 未満なら）、Go を勝手に入れず次のどちらかを案内して終える。

- https://go.dev/dl/ から Go を入れてもう一度 `/okf:setup` を打つ
- https://github.com/sori883/okf-cli/releases のバイナリを自分で置く

### 3. 置き場所を確かめる

`go env GOBIN` を調べ、空なら `go env GOPATH` の先頭のディレクトリの下の `bin` を置き場所にする（環境によって違うため決め打ちしない）。

そこに既に `okf`（Windows は `okf.exe`）があれば、その絶対パスで `--help` を流す。1 行目が手順 1 と違えば別の CLI で、`go install` が確認なしに上書きして消してしまう。導入せずにパスを示し、別の CLI を移すか、`GOBIN` で別の置き場所を選ぶかを利用者に決めてもらう。

### 4. `okf` を導入する

`sudo` を使わず次を流す。

```bash
go install github.com/sori883/okf-cli/cmd/okf@latest
```

置き場所の `okf` を絶対パスで呼び、手順 1 と同じ確認をして、`version` で版も確かめる。導入か確認に失敗したら、エラーを伝えて止まる。

### 5. `PATH` を確かめる

`command -v okf` で `PATH` の `okf` が手順 3 の置き場所を指すか確かめる。指さないとき、シェルの設定ファイルを勝手に書き換えない。利用者のシェルに合う 1 行を示し、書き足してよいか聞く。

同名の別の `okf` が先に見つかるときは、消したり上書きしたりせず、両方のパスを示し、`PATH` の順番の問題であることを伝える。

### 6. 結果を伝える

版と置き場所を短く伝える。保存場所は作らない（文書やチケットを最初に保存するときに聞く）。

- `PATH` の `okf` が置き場所を指しているとき: 入っているプラグインに応じて、`okf-knowledge` なら「文書を保存して」のように頼む、`okf-ticket` なら `/okf-ticket:ticket` と打てば使えると伝える。どちらも入っていなければ、使いたい方を入れるよう案内する。
- 指していないとき（書き足しを断られたときも）: 導入は済んだが、`PATH` を直して Claude Code を開き直すまで文書やチケットは扱えないと伝える。
