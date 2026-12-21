package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// newGraphCmd は okf graph を作る(設計 3.7)。
func newGraphCmd(dir string, g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "graph",
		Short: "Print the bundle graph",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			b, err := readBundle(dir, g)
			if err != nil {
				return err
			}

			w := cmd.OutOrStdout()

			switch g.format {
			case formatJSON:
				return writeJSON(w, graphJSON(b))
			case formatDot:
				return writeDot(w, b)
			case formatMermaid:
				return writeMermaid(w, b)
			default:
				return writeGraphText(w, b)
			}
		},
	}
}

func writeGraphText(w io.Writer, b *okf.Bundle) error {
	t := newTable(w, "")
	t.row("FROM", "TO", "VIA")

	for _, e := range b.Edges {
		t.row(cell(e.From), cell(e.To), string(e.Via))
	}

	return t.flush()
}

type graphNodeJSON struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type graphEdgeJSON struct {
	From string  `json:"from"`
	To   string  `json:"to"`
	Via  okf.Via `json:"via"`
}

func graphJSON(b *okf.Bundle) any {
	nodes := make([]graphNodeJSON, len(b.Concepts))
	for i, c := range b.Concepts {
		nodes[i] = graphNodeJSON{ID: c.ID, Type: c.Type, Title: c.Title}
	}

	edges := make([]graphEdgeJSON, len(b.Edges))
	for i, e := range b.Edges {
		edges[i] = graphEdgeJSON{From: e.From, To: e.To, Via: e.Via}
	}

	return struct {
		Nodes []graphNodeJSON `json:"nodes"`
		Edges []graphEdgeJSON `json:"edges"`
	}{nodes, edges}
}

// dotQuote は DOT の引用符付きの ID。" と \ をバックスラッシュでエスケープする。
var dotQuote = strings.NewReplacer(`\`, `\\`, `"`, `\"`)

// writeDot はすべての概念をノードとして先に書き、続いて辺を書く。
func writeDot(w io.Writer, b *okf.Bundle) error {
	var sb strings.Builder

	sb.WriteString("digraph okf {\n")

	for _, c := range b.Concepts {
		fmt.Fprintf(&sb, "  \"%s\";\n", dotQuote.Replace(c.ID))
	}

	for _, e := range b.Edges {
		fmt.Fprintf(&sb, "  \"%s\" -> \"%s\" [label=\"%s\"];\n", dotQuote.Replace(e.From), dotQuote.Replace(e.To), e.Via)
	}

	sb.WriteString("}\n")

	_, err := io.WriteString(w, sb.String())

	return err
}

// mermaidQuote は mermaid のラベルの " を #quot; にする。
var mermaidQuote = strings.NewReplacer(`"`, "#quot;")

// writeMermaid は概念を ID の昇順の番号(n0、n1、…)のノードとして書く。
func writeMermaid(w io.Writer, b *okf.Bundle) error {
	var sb strings.Builder

	sb.WriteString("flowchart LR\n")

	node := make(map[string]string, len(b.Concepts))
	for i, c := range b.Concepts {
		node[c.ID] = fmt.Sprintf("n%d", i)
		fmt.Fprintf(&sb, "  %s[\"%s\"]\n", node[c.ID], mermaidQuote.Replace(c.ID))
	}

	for _, e := range b.Edges {
		fmt.Fprintf(&sb, "  %s -->|\"%s\"| %s\n", node[e.From], e.Via, node[e.To])
	}

	_, err := io.WriteString(w, sb.String())

	return err
}
