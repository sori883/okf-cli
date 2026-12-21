package cli

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newShowCmd は okf show を作る(設計 3.6)。
func newShowCmd(dir string, g *globals) *cobra.Command {
	var computation bool

	cmd := &cobra.Command{
		Use:   "show <id>",
		Short: "Show one concept in detail",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			b, err := readBundle(dir, g)
			if err != nil {
				return err
			}

			c, err := b.Find(args[0])
			if err != nil {
				return withoutSuffixHint(err)
			}

			w, now := cmd.OutOrStdout(), time.Time(g.now)

			switch {
			case computation && slices.Contains(c.Attestation.Missing, okf.MissingType):
				return fmt.Errorf("%s: not an Attested Computation (type %q)", c.ID, c.Type)
			case computation && g.format == formatJSON:
				return writeJSON(w, computationJSON(c))
			case computation:
				return writeComputationText(w, c)
			case g.format == formatJSON:
				return writeJSON(w, showJSON(b, c, now))
			default:
				return writeShowText(w, b, c, now)
			}
		},
	}
	cmd.Flags().BoolVar(&computation, "computation", false, "show the Attested Computation contract and its computation")

	return cmd
}

// withoutSuffixHint は、概念が見つからない error から、.md を付けた ID への案内を除く。ステップ 2 のケース
// show/unknown-id が、その ID への okf show の文を完全一致で固定しているため(D73)。
func withoutSuffixHint(err error) error {
	if e, ok := errors.AsType[*okf.NoConceptError](err); ok && e.Hint != "" {
		return &okf.NoConceptError{ID: e.ID, Reason: e.Reason}
	}

	return err
}

// section は show の 2〜5 の部分。見出しの前に空行を置き、行を 2 つの空白で字下げする。
// header が nil なら見出しの行のない表、rows が空なら (none)。
type section struct {
	title  string
	header []string
	rows   [][]string
}

func (s section) write(w io.Writer) error {
	if _, err := fmt.Fprintf(w, "\n%s\n", s.title); err != nil {
		return err
	}

	if len(s.rows) == 0 {
		_, err := io.WriteString(w, "  (none)\n")

		return err
	}

	t := newTable(w, "  ")
	if s.header != nil {
		t.row(s.header...)
	}

	for _, r := range s.rows {
		t.row(r...)
	}

	return t.flush()
}

// writeShowText は概念を 5 つの部分で書く(設計 3.6)。
func writeShowText(w io.Writer, b *okf.Bundle, c *okf.Concept, now time.Time) error {
	var sb strings.Builder

	t := newTable(&sb, "")
	t.row("id", cell(c.ID))
	t.row("path", cell(c.Path))
	t.row("type", cell(c.Type))
	t.row("title", cell(c.Title))
	t.row("description", cell(c.Description))
	t.row("resource", cell(c.Resource))
	t.row("tags", cell(strings.Join(c.Tags, ", ")))
	t.row("status", statusCell(c.Status))
	t.row("superseded_by", cell(c.SupersededBy))
	t.row("tier", string(c.Tier))
	t.row("freshness", string(c.Freshness(now)))
	t.row("stale_after", timestampCell(c.StaleAfter))
	t.row("generated", generatedCell(c.Generated))
	t.row("attestable", attestableCell(c.Attestation))

	if err := t.flush(); err != nil {
		return err
	}

	current := section{title: "verified (current)"}
	stale := section{title: "verified (not current)"}

	for _, v := range c.Verified {
		row := []string{cell(string(v.By)), timestampCell(v.At)}
		if v.Current {
			current.rows = append(current.rows, row)
		} else {
			stale.rows = append(stale.rows, row)
		}
	}

	sources := section{title: "sources", header: []string{"ID", "RESOURCE", "AUTHOR", "USAGE_COUNT", "USAGE_WINDOW", "LAST_MODIFIED"}}
	for _, s := range c.Sources {
		sources.rows = append(sources.rows, []string{
			cell(s.ID), cell(s.Resource), cell(string(s.Author)), countCell(s.UsageCount), windowCell(s.UsageWindow), timestampCell(s.LastModified),
		})
	}

	outgoing := section{title: "outgoing", header: []string{"VIA", "VALUE", "TARGET"}}
	for _, r := range c.Refs {
		outgoing.rows = append(outgoing.rows, []string{string(r.Via), cell(r.Value), targetCell(r)})
	}

	incoming := section{title: "incoming", header: []string{"FROM", "VIA"}}
	for _, e := range b.Incoming(c.ID) {
		incoming.rows = append(incoming.rows, []string{cell(e.From), string(e.Via)})
	}

	for _, s := range []section{current, stale, sources, outgoing, incoming} {
		if err := s.write(&sb); err != nil {
			return err
		}
	}

	_, err := io.WriteString(w, sb.String())

	return err
}

// statusCell は status の生の値。語彙外なら (unknown) を付ける。
func statusCell(s okf.Status) string {
	if s.Known() {
		return string(s)
	}

	return cell(string(s)) + " (unknown)"
}

// generatedCell は "<by> at <時刻>"。
func generatedCell(g *okf.Generated) string {
	if g == nil {
		return "-"
	}

	return cell(string(g.By)) + " at " + timestampCell(g.At)
}

func countCell(n *int64) string {
	if n == nil {
		return "-"
	}

	return strconv.FormatInt(*n, 10)
}

func windowCell(w *okf.Window) string {
	if w == nil {
		return "-"
	}

	return formatTime(w.From) + "/" + formatTime(w.To)
}

// targetCell は参照の先。バンドルの中は concept <id>、file <path>(あるが概念でない)、missing <path>。
// バンドルルートのディレクトリ(Path が "")は "." と書く。
func targetCell(r okf.Ref) string {
	if r.Target.Kind != okf.ResolvedInBundle {
		return string(r.Target.Kind)
	}

	p := "."
	if r.Target.Path != "" {
		p = quoteControl(r.Target.Path)
	}

	switch {
	case r.Concept != "":
		return "concept " + quoteControl(r.Concept)
	case r.Exists:
		return "file " + p
	default:
		return "missing " + p
	}
}

// showConceptJSON は okf show --format json の出力。フィールドの順が JSON の順(設計 3.6)。
type showConceptJSON struct {
	ID                string             `json:"id"`
	Path              string             `json:"path"`
	Type              string             `json:"type"`
	Title             string             `json:"title"`
	Description       string             `json:"description"`
	Resource          string             `json:"resource"`
	Tags              []string           `json:"tags"`
	Status            okf.Status         `json:"status"`
	StatusKnown       bool               `json:"status_known"`
	SupersededBy      string             `json:"superseded_by"`
	Tier              okf.TrustTier      `json:"tier"`
	Freshness         okf.Freshness      `json:"freshness"`
	StaleAfter        *timestampJSON     `json:"stale_after"`
	Generated         *generatedJSON     `json:"generated"`
	Verified          []verificationJSON `json:"verified"`
	Sources           []sourceJSON       `json:"sources"`
	Attestable        bool               `json:"attestable"`
	AttestableMissing []string           `json:"attestable_missing"`
	Outgoing          []refJSON          `json:"outgoing"`
	Incoming          []incomingJSON     `json:"incoming"`
	Frontmatter       string             `json:"frontmatter"`
}

type generatedJSON struct {
	By okf.Actor      `json:"by"`
	At *timestampJSON `json:"at"`
}

type verificationJSON struct {
	By      okf.Actor      `json:"by"`
	At      *timestampJSON `json:"at"`
	Current bool           `json:"current"`
}

type sourceJSON struct {
	ID           string         `json:"id"`
	Resource     string         `json:"resource"`
	Title        string         `json:"title"`
	Author       okf.Actor      `json:"author"`
	UsageCount   *int64         `json:"usage_count"`
	UsageWindow  *windowJSON    `json:"usage_window"`
	LastModified *timestampJSON `json:"last_modified"`
}

type windowJSON struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type refJSON struct {
	Via     okf.Via            `json:"via"`
	Value   string             `json:"value"`
	Kind    okf.ResolutionKind `json:"kind"`
	Path    string             `json:"path"`
	Exists  bool               `json:"exists"`
	Concept string             `json:"concept"`
}

type incomingJSON struct {
	From string  `json:"from"`
	Via  okf.Via `json:"via"`
}

func showJSON(b *okf.Bundle, c *okf.Concept, now time.Time) showConceptJSON {
	j := showConceptJSON{
		ID:                c.ID,
		Path:              c.Path,
		Type:              c.Type,
		Title:             c.Title,
		Description:       c.Description,
		Resource:          c.Resource,
		Tags:              list(c.Tags),
		Status:            c.Status,
		StatusKnown:       c.Status.Known(),
		SupersededBy:      c.SupersededBy,
		Tier:              c.Tier,
		Freshness:         c.Freshness(now),
		StaleAfter:        newTimestampJSON(c.StaleAfter),
		Verified:          []verificationJSON{},
		Sources:           []sourceJSON{},
		Attestable:        c.Attestation.Attestable,
		AttestableMissing: list(c.Attestation.Missing),
		Outgoing:          []refJSON{},
		Incoming:          []incomingJSON{},
		Frontmatter:       c.Frontmatter,
	}

	if c.Generated != nil {
		j.Generated = &generatedJSON{By: c.Generated.By, At: newTimestampJSON(c.Generated.At)}
	}

	for _, v := range c.Verified {
		j.Verified = append(j.Verified, verificationJSON{By: v.By, At: newTimestampJSON(v.At), Current: v.Current})
	}

	for _, s := range c.Sources {
		sj := sourceJSON{
			ID: s.ID, Resource: s.Resource, Title: s.Title, Author: s.Author,
			UsageCount: s.UsageCount, LastModified: newTimestampJSON(s.LastModified),
		}
		if s.UsageWindow != nil {
			sj.UsageWindow = &windowJSON{From: formatTime(s.UsageWindow.From), To: formatTime(s.UsageWindow.To)}
		}

		j.Sources = append(j.Sources, sj)
	}

	for _, r := range c.Refs {
		j.Outgoing = append(j.Outgoing, refJSON{
			Via: r.Via, Value: r.Value, Kind: r.Target.Kind, Path: r.Target.Path, Exists: r.Exists, Concept: r.Concept,
		})
	}

	for _, e := range b.Incoming(c.ID) {
		j.Incoming = append(j.Incoming, incomingJSON{From: e.From, Via: e.Via})
	}

	return j
}

// writeComputationText は Attested Computation の契約と computation の本体を書く(設計 3.6 の --computation)。
func writeComputationText(w io.Writer, c *okf.Concept) error {
	var sb strings.Builder

	executor, receipt := "-", "-"
	if c.Executor != nil {
		executor, receipt = cell(c.Executor.Resource), cell(strings.Join(c.Executor.Receipt, ", "))
	}

	attester := "-"
	if c.Attester != nil {
		attester = cell(c.Attester.Resource)
	}

	t := newTable(&sb, "")
	t.row("id", cell(c.ID))
	t.row("runtime", cell(c.Runtime))
	t.row("executor", executor)
	t.row("receipt", receipt)
	t.row("attester", attester)
	t.row("attestable", attestableCell(c.Attestation))

	if err := t.flush(); err != nil {
		return err
	}

	params := section{title: "parameters", header: []string{"NAME", "TYPE", "REQUIRED"}}
	for _, p := range c.Parameters {
		params.rows = append(params.rows, []string{cell(p.Name), cell(p.Type), yesNo(p.Required)})
	}

	if err := params.write(&sb); err != nil {
		return err
	}

	switch comp := c.Computation; {
	case comp == nil:
		sb.WriteString("\ncomputation (missing)\n")
	case comp.Path == "":
		sb.WriteString("\ncomputation (inline)\n" + codeBlock(comp.Code))
	default:
		sb.WriteString("\ncomputation (file " + quoteControl(comp.Path) + ")\n" + codeBlock(comp.Code))
	}

	_, err := io.WriteString(w, sb.String())

	return err
}

// codeBlock は computation の本体をそのまま返す。空でなく、改行で終わらなければ 1 つ足す。
func codeBlock(code string) string {
	if code != "" && !strings.HasSuffix(code, "\n") {
		return code + "\n"
	}

	return code
}

// showComputationJSON は okf show --computation --format json の出力(設計 3.6)。
type showComputationJSON struct {
	ID                string          `json:"id"`
	Runtime           string          `json:"runtime"`
	Parameters        []parameterJSON `json:"parameters"`
	Executor          *executorJSON   `json:"executor"`
	Attester          *attesterJSON   `json:"attester"`
	Computation       *codeJSON       `json:"computation"`
	Attestable        bool            `json:"attestable"`
	AttestableMissing []string        `json:"attestable_missing"`
}

type parameterJSON struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
}

type executorJSON struct {
	Resource string   `json:"resource"`
	Receipt  []string `json:"receipt"`
}

type attesterJSON struct {
	Resource string `json:"resource"`
}

type codeJSON struct {
	Path string `json:"path"`
	Code string `json:"code"`
}

func computationJSON(c *okf.Concept) showComputationJSON {
	j := showComputationJSON{
		ID:                c.ID,
		Runtime:           c.Runtime,
		Parameters:        []parameterJSON{},
		Attestable:        c.Attestation.Attestable,
		AttestableMissing: list(c.Attestation.Missing),
	}

	for _, p := range c.Parameters {
		j.Parameters = append(j.Parameters, parameterJSON{Name: p.Name, Type: p.Type, Required: p.Required})
	}

	if c.Executor != nil {
		j.Executor = &executorJSON{Resource: c.Executor.Resource, Receipt: list(c.Executor.Receipt)}
	}

	if c.Attester != nil {
		j.Attester = &attesterJSON{Resource: c.Attester.Resource}
	}

	if c.Computation != nil {
		j.Computation = &codeJSON{Path: c.Computation.Path, Code: c.Computation.Code}
	}

	return j
}
