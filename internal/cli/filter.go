package cli

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/sori883/okf-cli/internal/okf"
)

// このファイルは list、review、search に共通の絞り込みのフラグを置く。どのフラグも、読んだ値を okf.Query に
// 直に入れる。

// addFilters は、3 つのコマンドのどれもが受けるフラグ(設計 3.13)を cmd に足す。
func addFilters(cmd *cobra.Command, q *okf.Query) {
	f := cmd.Flags()
	// StringArrayVar は最初の値でリストを置き換えるので、--filter type=T が先に足した値を消す。
	f.Func("type", "keep concepts of this `type` (repeatable)", appendTo(&q.Types))
	f.Func("tag", "keep concepts with this `tag` (repeatable)", appendTo(&q.Tags))
	f.Func("filter", "keep concepts with this value of a frontmatter key, as `KEY=VALUE` (repeatable)", func(s string) error {
		key, value, _ := strings.Cut(s, "=")
		if key == "" || value == "" {
			return errors.New("want KEY=VALUE")
		}

		q.Filter(key, value)

		return nil
	})
}

// addListFilters は okf list のフラグ(設計 3.5)をすべて cmd に足す。
func addListFilters(cmd *cobra.Command, q *okf.Query) {
	addFilters(cmd, q)

	q.HideDeprecated = true

	f := cmd.Flags()
	f.Func("status", "keep concepts with this `status` (repeatable)", appendTo(&q.Statuses))
	f.Var((*tierList)(&q.Tiers), "tier", "keep concepts in this trust `tier`: unverified, machine-confirmed, or human-reviewed (repeatable)")
	f.BoolVar(&q.Stale, "stale", false, "keep concepts that are not fresh at --now")
	f.BoolVar(&q.Fresh, "fresh", false, "keep concepts that are fresh at --now")
	f.BoolVar(&q.Current, "current", false, "keep current knowledge and follow superseded_by")
	f.BoolFunc("include-deprecated", "keep deprecated concepts, which are left out unless --status is given", func(s string) error {
		include, err := strconv.ParseBool(s)
		q.HideDeprecated = !include

		return err
	})
	cmd.MarkFlagsMutuallyExclusive("stale", "fresh")
	cmd.MarkFlagsMutuallyExclusive("current", "include-deprecated")
}

// appendTo は、フラグの値を list に足す関数を返す。
func appendTo[T ~string](list *[]T) func(string) error {
	return func(s string) error {
		*list = append(*list, T(s))

		return nil
	}
}

// tierList は --tier の値。信頼のティアの 3 つの値だけを、フラグを読むときに受ける(設計 3.5)。
type tierList []okf.TrustTier

func (l *tierList) String() string {
	s := make([]string, len(*l))
	for i, t := range *l {
		s[i] = string(t)
	}

	return strings.Join(s, ",")
}

func (l *tierList) Set(s string) error {
	t := okf.TrustTier(s)
	if !slices.Contains([]okf.TrustTier{okf.Unverified, okf.MachineConfirmed, okf.HumanReviewed}, t) {
		return errors.New("want unverified, machine-confirmed, or human-reviewed")
	}

	*l = append(*l, t)

	return nil
}

func (*tierList) Type() string { return "tier" }
