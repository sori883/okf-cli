package refimpl

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sori883/okf-cli/okfconformance"
)

// CheckBundle は okfconformance.BundleChecker を満たす(§11.1)。
func (*Impl) CheckBundle(root string) (okfconformance.BundleReport, error) {
	b, err := scan(root)
	if err != nil {
		return okfconformance.BundleReport{}, err
	}
	var vs []okfconformance.Violation
	add := func(rel, reason string) {
		vs = append(vs, okfconformance.Violation{File: rel, Reason: reason})
	}
	files := b.mdFiles()
	slices.Sort(files)
	for _, rel := range files {
		data, _ := b.read(rel)
		fm, body, has, err := splitFrontmatter(data)
		if err != nil {
			// 閉じのない frontmatter の扱いを仕様は決めていない。参照実装は本文とみなす。
			has, body = false, data
		}
		if has {
			if _, err := parseFrontmatter(fm); err != nil {
				add(rel, "frontmatter is not a YAML mapping: "+err.Error())
			}
		}
		switch base := path.Base(rel); {
		case base == "log.md":
			if has {
				add(rel, "log.md has frontmatter")
			}
			for _, h := range badLogHeadings(body) {
				add(rel, "date heading is not YYYY-MM-DD: "+h)
			}
		case base == "index.md" && path.Dir(rel) != ".":
			if has {
				add(rel, "subdirectory index.md has frontmatter")
			}
		}
	}
	return okfconformance.BundleReport{Conformant: len(vs) == 0, Violations: vs}, nil
}

// Warnings は okfconformance.WarningReporter を満たす。
func (*Impl) Warnings(root string) ([]okfconformance.Warning, error) {
	b, err := scan(root)
	if err != nil {
		return nil, err
	}
	var ws []okfconformance.Warning
	add := func(rel string, kind okfconformance.WarningKind, detail string) {
		ws = append(ws, okfconformance.Warning{File: rel, Kind: kind, Detail: detail})
	}
	for _, d := range loadDocs(b) {
		if isReserved(d.rel) {
			continue
		}
		if !d.isConcept() {
			add(d.rel, okfconformance.WarnNotAConcept, "no frontmatter or no type")
			continue
		}
		requireKeys := func(family string, keys ...string) {
			for i, e := range list(get(d.fm, family)) {
				for _, k := range keys {
					if absent(get(e, k)) {
						add(d.rel, okfconformance.WarnMissingRequiredKey, fmt.Sprintf("%s[%d] has no %s", family, i, k))
					}
				}
			}
		}
		requireKeys("verified", "by", "at")
		requireKeys("sources", "resource")
		requireKeys("parameters", "name", "type")
		if g := get(d.fm, "generated"); !absent(g) && absent(get(g, "by")) {
			add(d.rel, okfconformance.WarnMissingRequiredKey, "generated has no by")
		}
		if n := get(d.fm, "stale_after"); !absent(n) {
			if _, ok := parseTimestamp(n); !ok {
				add(d.rel, okfconformance.WarnMalformedValue, "stale_after is malformed")
			}
		}
	}
	return ws, nil
}

// quote は文字列を YAML のダブルクォートの文字列にする(JSON の文字列は YAML 1.2 として正しい)。
func quote(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(b.String(), "\n")
}

// SetFrontmatterField は okfconformance.Producer を満たす。
// 変えるキーの行だけを書き換え、ほかの行はそのまま残す(§4、§4.1)。
func (*Impl) SetFrontmatterField(src []byte, key, value string) ([]byte, error) {
	fm, body, has, err := splitFrontmatter(src)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, errors.New("no frontmatter")
	}
	m, err := parseFrontmatter(fm)
	if err != nil {
		return nil, err
	}
	lines := strings.SplitAfter(string(fm), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	newLine := key + ": " + quote(value) + "\n"
	start, end := -1, len(lines)
	for i := 0; i+1 < len(m.Content); i += 2 {
		if start >= 0 {
			end = m.Content[i].Line - 1
			break
		}
		if m.Content[i].Value == key {
			start = m.Content[i].Line - 1
		}
	}
	if start >= 0 {
		lines = slices.Replace(lines, start, end, newLine)
	} else {
		lines = append(lines, newLine)
	}
	return []byte("---\n" + strings.Join(lines, "") + "---\n" + string(body)), nil
}

// CreateConcept は okfconformance.Producer を満たす。予約ファイル名は断る(§3.1)。
func (*Impl) CreateConcept(root, id, typ string) error {
	clean := path.Clean(id)
	if clean != id || strings.HasPrefix(id, "/") || strings.HasPrefix(id, "..") {
		return fmt.Errorf("invalid concept id %q", id)
	}
	for _, seg := range strings.Split(id, "/") {
		if strings.HasPrefix(seg, ".") {
			return fmt.Errorf("invalid concept id %q", id)
		}
	}
	if base := path.Base(id); base == "index" || base == "log" {
		return fmt.Errorf("%s.md is a reserved filename", base)
	}
	p := filepath.Join(root, filepath.FromSlash(id)+".md")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString("---\ntype: " + quote(typ) + "\n---\n")
	return errors.Join(err, f.Close())
}

// RegenerateIndex は okfconformance.Producer を満たす。
// 既存のバンドルルートの index.md の frontmatter は、バイト列のまま残す(§8.1)。
func (*Impl) RegenerateIndex(root string) error {
	b, err := scan(root)
	if err != nil {
		return err
	}
	fm := []byte("okf_version: \"0.3\"\n")
	if data, ok := b.read("index.md"); ok {
		if old, _, has, err := splitFrontmatter(data); has && err == nil {
			fm = old
		}
	}
	var sb strings.Builder
	sb.WriteString("---\n")
	sb.Write(fm)
	sb.WriteString("---\n\n# Concepts\n\n")
	docs := loadDocs(b)
	slices.SortFunc(docs, func(x, y doc) int { return strings.Compare(x.rel, y.rel) })
	for _, d := range docs {
		if !d.isConcept() || path.Dir(d.rel) != "." {
			continue
		}
		desc, _ := scalar(get(d.fm, "description"))
		fmt.Fprintf(&sb, "* [%s](%s) - %s\n", conceptID(d.rel), escapePath(d.rel), oneLine(desc))
	}
	var dirs []string
	for dir := range b.dirs {
		if !strings.Contains(dir, "/") {
			dirs = append(dirs, dir)
		}
	}
	if len(dirs) > 0 {
		slices.Sort(dirs)
		sb.WriteString("\n# Directories\n\n")
		for _, dir := range dirs {
			fmt.Fprintf(&sb, "* [%s](%s/)\n", dir, escapePath(dir))
		}
	}
	return os.WriteFile(filepath.Join(root, "index.md"), []byte(sb.String()), 0o644)
}

// escapePath はパスを区切りごとに percent-encoding する(§6)。
func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
