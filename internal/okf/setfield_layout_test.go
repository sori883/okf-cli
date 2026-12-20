package okf_test

import (
	"testing"

	"github.com/sori883/okf-cli/internal/okf"
)

// FuzzSetField が見つけた、YAML のまれな書き方。断るのではなく、決まったバイト列に書き換える。
func TestSetFieldUnusualLayouts(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, src, key, value, want string
	}{
		{
			name: "explicit key on its own indented line",
			src:  "---\n?\n  k\n: v\n---\n", key: "title", value: "T",
			want: "---\n?\n  k\n: v\ntitle: \"T\"\n---\n",
		},
		{
			name: "tagged first key",
			src:  "---\n!t k: v\n---\n", key: "title", value: "T",
			want: "---\n!t k: v\ntitle: \"T\"\n---\n",
		},
		{
			name: "tagged and anchored mapping",
			src:  "---\n&m !!map\ntype: X\n---\n", key: "title", value: "T",
			want: "---\n&m !!map\ntype: X\ntitle: \"T\"\n---\n",
		},
		{
			name: "document end marker after a lone CR",
			src:  "---\ntype: X\r...\n---\n", key: "title", value: "T",
			want: "---\ntype: X\rtitle: \"T\"\n...\n---\n",
		},
		{
			name: "block scalar indicator at the mapping column",
			src:  "---\ntype:\n>\n---\n", key: "type", value: "Metric",
			want: "---\ntype:\n \"Metric\"\n---\n",
		},
		{
			name: "block scalar with content at the mapping column",
			src:  "---\ntype: X\ntitle:\n|\n old\nstatus: draft\n---\n", key: "title", value: "T",
			want: "---\ntype: X\ntitle:\n \"T\"\nstatus: draft\n---\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := okf.SetField([]byte(tc.src), tc.key, tc.value)
			if err != nil {
				t.Fatalf("SetField(%q, %q, %q): %v", tc.src, tc.key, tc.value, err)
			}

			if string(got) != tc.want {
				t.Errorf("SetField(%q, %q, %q) =\n%q\nwant\n%q", tc.src, tc.key, tc.value, got, tc.want)
			}
		})
	}
}
