---
type: Reference
---

# Links

- 相対(§6 規則 3): [target](target.md)
- `./` 付きの相対: [target2](./target2.md)
- `..` を含む相対: [other](../b/other.md)
- バンドルルートから(§6 規則 2): [abs](/b/abs.md)
- フラグメント付き: [frag](frag.md#section)
- 参照スタイル: [reference style][r1]
- percent-encoding: [space](my%20concept.md)
- URL(§6 規則 1): [url](https://example.com/a/target.md)
- 資産: [asset](diagram.png)
- ディレクトリ: [dir](../b/)
- 予約ファイル: [index](../b/index.md) と [log](../log.md)
- 画像はリンクではない(CommonMark): ![image](image-target.md)
- `#` の percent-encoding: [hash](metric%23old.md)
- 概念ではない .md: [readme](../README.md)
- 壊れたリンク(§6.1): [broken](missing.md)
- 大文字小文字の違い(§6): [case](Case-Target.md)
- バンドル外(§6): [outside](../../outside.md)
- wikilink はリンクではない(§6.1): [[wiki]] と [[a/wiki]]
- コードスパンの中はリンクではない: `[code](code-span.md)`

```markdown
[fenced](fenced.md)
```

[r1]: ../b/ref.md
