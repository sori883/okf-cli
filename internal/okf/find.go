package okf

import (
	"slices"
	"strings"
)

// このファイルは、ID で概念を探すことと、見つからないときに言う理由を置く(決定 D73)。
// okf set、verify、revise、show は、どれも Find を通して同じ文を出す。

// notConcept は、.md のファイルが概念でない理由。Read が概念かどうかを決める場所(addMarkdown)で決まる。
type notConcept int

const (
	isConcept           notConcept = iota
	reservedFile                   // index.md、log.md(§3.1)
	badFrontmatter                 // frontmatter のブロックが 1 つの YAML のマッピングとして読めない(§11.1 規則 1)
	byteOrderMark                  // D06
	notUTF8                        // D07
	unclosedFrontmatter            // D08
	noFrontmatter
	noType
	typeNotString // D14
)

// notConceptText は、概念でない理由の 2 つの文。
type notConceptText struct {
	// warning は okf check の not-a-concept の警告の文(設計 2.3)。予約ファイルと、frontmatter の違反が
	// 別に出るファイルには出さないので ""。
	warning string
	// advice は、その ID を渡した人に言う理由と、次にすること。"<パス> is there, but " の後ろに続く。
	// 仕様や YAML を知らない人にも、ファイルの何が妨げかが分かるように、ファイルに見えているもので書く。
	advice string
}

var notConceptTexts = map[notConcept]notConceptText{
	reservedFile: {
		advice: `files named index.md and log.md hold the listing of a directory and the update log, so okf never reads them as concepts; keep a concept in a file with another name`,
	},
	badFrontmatter: {
		advice: `okf cannot read the block between the "---" lines at its top; run "okf check" to see what is wrong, fix it in an editor, then run again`,
	},
	byteOrderMark: {
		warning: "file starts with a byte order mark",
		advice:  `it starts with a byte order mark, an invisible character that some editors add; save it as UTF-8 without a byte order mark (BOM), then run again`,
	},
	notUTF8: {
		warning: "file is not valid UTF-8",
		advice:  `its text is not saved as UTF-8; save it as UTF-8 in an editor, then run again`,
	},
	unclosedFrontmatter: {
		warning: "frontmatter has no closing --- line",
		advice:  `the block that starts with "---" on its first line never ends; add a line with only --- after the last key, then run again`,
	},
	noFrontmatter: {
		warning: "no frontmatter",
		advice:  `it does not start with a block of keys between two "---" lines; add one at the top with a type, such as type: Metric, then run again`,
	},
	noType: {
		warning: "frontmatter has no type",
		advice:  `the block between the "---" lines at its top has no type, or its type is empty; give it one type line, such as type: Metric, in an editor, then run again`,
	},
	typeNotString: {
		warning: "type is not a string",
		advice:  `its type is a list or a mapping, not one value; write one value, such as type: Metric, in an editor, then run again`,
	},
}

func (n notConcept) text() notConceptText { return notConceptTexts[n] }

// NoConceptError は、ID が id の概念がないことを表す。ErrNoConcept を包む。
// 文は "<ID>: no such concept" で、Reason と Hint があれば、この順に ": " を挟んで続く。
type NoConceptError struct {
	ID string
	// Reason は、ID が名指すファイルがバンドルにあるのに概念でない理由と、次にすること。ファイルがなければ ""。
	Reason string
	// Hint は、.md を付けた ID への、付けない形の案内。付けない ID の概念がなければ ""。
	Hint string
}

func (e *NoConceptError) Error() string {
	more := slices.DeleteFunc([]string{e.Reason, e.Hint}, func(s string) bool { return s == "" })

	return strings.Join(append([]string{e.ID, ErrNoConcept.Error()}, more...), ": ")
}

// Unwrap は ErrNoConcept を返す。
func (e *NoConceptError) Unwrap() error { return ErrNoConcept }

// Find は ID が id の概念を返す。ID は完全一致で探す(ID の規則 D51 はかけない)。
// なければ *NoConceptError(ErrNoConcept)。id に当たるファイル <id>.md がバンドルにあるのに概念でなければ、
// その理由を持つ。.md を付けた ID なら、そのファイルが概念でない理由と、付けない ID の概念への案内を持つ。
// 見るのは Read が走査したファイルだけで、ファイルシステムは見ない。走査が飛ばすもの(シンボリックリンク、
// ディレクトリ、. で始まる名前)は、ないものと同じ。
func (b *Bundle) Find(id string) (*Concept, error) {
	if c := b.Concept(id); c != nil {
		return c, nil
	}

	e := &NoConceptError{ID: id}

	named, suffixed := strings.CutSuffix(id, ".md")

	switch {
	case b.notConcepts[id+".md"] != isConcept:
		e.Reason = b.whyNot(id + ".md")
	case suffixed && b.notConcepts[id] != isConcept:
		e.Reason = b.whyNot(id)
	}

	// 理由があっても、付けない ID の概念があれば案内する(report.md と、概念でない report.md.md)。
	if suffixed && b.Concept(named) != nil {
		e.Hint = `concept IDs are written without ".md"; use ` + named
	}

	return nil, e
}

// whyNot は、概念でない .md のファイル p について言う文。
func (b *Bundle) whyNot(p string) string {
	return p + " is there, but " + b.notConcepts[p].text().advice
}
