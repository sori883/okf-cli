---
name: knowledge
description: "Save, find, read, update, retire, and delete Markdown documents for later reuse (meeting notes, memos, design decisions, procedures, research findings) using okf. 議事録、メモ、設計の決定、手順、調べた結果などを後で使うために保存するときと、保存した文書を探す、読む、直す、廃止する、削除するときに使う（「文書を保存して」「あのメモを探して」「資料を読んで」「直して」など、利用者が OKF と言わなくても起動する）。Use when asked to save notes, look up a memo, read docs, update a decision, or retire or delete an outdated doc, even without mentioning OKF. 対象外 (Do NOT use for): README やソースコードの修正、添付ファイルの要約、その場限りの返答、やることや作業の進み具合の管理、Word・PDF・Google ドキュメントなど形式を指定した文書、別の保存先を指定された依頼、パスを指定された普通のファイルを読むだけの依頼 (editing README/source code, summarizing attachments, one-off replies, tracking to-dos or work progress, Word/PDF/Google Docs, another specified save location, or just reading a regular file at a given path)."
---

# 文書の保存・検索・更新

利用者は OKF を知らない。利用者への説明では「文書」「保存場所」などの日常語を使い、概念・バンドル・frontmatter といった内部用語を押し付けない。

## 手順

### 1. 共通の決まりに従う

Skill ツールで `okf:common` を読み込み、`okf` が使えることを確かめて、保存場所を決める。守ることと仕上げの手順もそこにある。読み込めなければ、推測で進めずに利用者に知らせて止まる。

### 2. 手順書を読む

依頼に応じて読む（両方が必要なときは両方）。

- 探す・読む・つながりを調べる → `${CLAUDE_SKILL_DIR}/references/read.md`
- 保存・更新・廃止・削除・確認の記録 → `${CLAUDE_SKILL_DIR}/references/write.md`

## 完了報告

作業が終わったら、対象文書のパスと結果（保存・更新・廃止・削除・参照など）を利用者に短く報告する。チケットにつないだときは、そのチケットも伝える。
