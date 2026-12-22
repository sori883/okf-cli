package okf

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode/utf8"
)

// writeFile は r の name(バンドル相対パス)の中身を data にする。どの書き込みもこれを通す(D55)。
// 同じディレクトリの一時ファイル(.okf-<名前>-<乱数>.tmp。. で始まるのでバンドルの一部ではない)に
// 書いて rename するので、読む側には元の中身か新しい中身のどちらかだけが見える。
// create なら、先に name を O_CREATE|O_EXCL で作って、既存のファイルもシンボリックリンクも上書きしない。
// 置き換えるなら、name は通常のファイルでなければならない(シンボリックリンクを置き換えない。D01)。
// 失敗したら一時ファイルと、create で作った空のファイルを消し、元のファイルを残す。
func writeFile(r *os.Root, name string, data []byte, create bool) error {
	if create {
		f, err := r.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return pathError(name, err)
		}

		_ = f.Close()

		if err := replaceFile(r, name, data, 0); err != nil {
			_ = r.Remove(name)

			return err
		}

		return nil
	}

	fi, err := r.Lstat(name)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return replaceFile(r, name, data, 0)
	case err != nil:
		return pathError(name, err)
	case !fi.Mode().IsRegular():
		return notRegular(name, fi.Mode())
	}

	return replaceFile(r, name, data, fi.Mode().Perm())
}

// replaceFile は一時ファイルに data を書いて name へ rename する。perm が 0 でなければ一時ファイルの
// 権限を perm にする(置き換える元のファイルの権限を保つ。0 なら umask に従う)。失敗したら一時ファイルを消す。
func replaceFile(r *os.Root, name string, data []byte, perm fs.FileMode) error {
	tmp := path.Join(path.Dir(name), ".okf-"+shorten(path.Base(name), 64)+"-"+rand.Text()+".tmp")

	if err := writeNew(r, tmp, data, perm); err != nil {
		return pathError(name, err)
	}

	if err := r.Rename(tmp, name); err != nil {
		_ = r.Remove(tmp)

		return pathError(name, err)
	}

	return nil
}

// writeNew は新しいファイル name を作って data を書き、ディスクに書き出す。書けなければ作ったファイルを消す。
func writeNew(r *os.Root, name string, data []byte, perm fs.FileMode) error {
	f, err := r.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}

	_, err = f.Write(data)
	if err == nil && perm != 0 {
		err = f.Chmod(perm)
	}

	if err == nil {
		err = f.Sync()
	}

	if err = errors.Join(err, f.Close()); err != nil {
		_ = r.Remove(name)
	}

	return err
}

// shorten は s を、文字の途中で切らずに n バイト以下にする(一時ファイルの名前が長くなりすぎないように)。
func shorten(s string, n int) string {
	for len(s) > n {
		_, size := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-size]
	}

	return s
}

// pathError は書き込みの error を、バンドル相対パス p と OS の error の文にする。*fs.PathError を外すのは、
// 一時ファイルの名前と、os.Root の操作の名前を見せないため。
func pathError(p string, err error) error {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		err = pe.Err
	}

	return fmt.Errorf("%s: %w", p, err)
}

// readRegular は r の name が通常のファイルなら中身を返す。なければ exists は false。シンボリックリンクなど
// 通常のファイルでないものは、たどらずに error にする(D01。置き換えると元のものが消える)。
// 大文字と小文字を区別しないファイルシステムで、name が別の名前のファイル(index.md に対する概念 Index.md)を
// 指すときも error にする。そのファイルを name として置き換えると消えるため。
func readRegular(r *os.Root, name string) (data []byte, exists bool, err error) {
	fi, err := r.Lstat(name)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, pathError(name, err)
	case !fi.Mode().IsRegular():
		return nil, false, notRegular(name, fi.Mode())
	}

	if err := checkEntryName(r, name); err != nil {
		return nil, false, err
	}

	data, err = r.ReadFile(name)
	if err != nil {
		return nil, false, pathError(name, err)
	}

	return data, true, nil
}

// checkEntryName は、あると分かっている name が、ディレクトリにちょうどその名前で入っていることを確かめる。
func checkEntryName(r *os.Root, name string) error {
	dir, base := path.Dir(name), path.Base(name)

	entries, err := fs.ReadDir(r.FS(), dir)
	if err != nil {
		return pathError(dir, err)
	}

	for _, e := range entries {
		if e.Name() == base {
			return nil
		}
	}

	for _, e := range entries {
		if strings.EqualFold(e.Name(), base) {
			return fmt.Errorf("%s: the file system gives this name to %s, whose letter case differs, and okf matches names letter by letter; rename %s, or use its exact name", name, path.Join(dir, e.Name()), path.Join(dir, e.Name()))
		}
	}

	return fmt.Errorf("%s: the file system gives this name to another file, whose name is written differently; check the name in a file manager, then run again", name)
}

// notRegular は、name が通常のファイルでないこと(D01)を、何であるかと次にすることを添えて言う。
func notRegular(name string, mode fs.FileMode) error {
	what := "a special file, not an ordinary file"

	switch {
	case mode&fs.ModeSymlink != 0:
		what = "a symbolic link, which okf does not follow or replace"
	case mode.IsDir():
		what = "a directory, not a file"
	}

	return fmt.Errorf("%s: not a regular file: it is %s; move it away or replace it with an ordinary file, then run again", name, what)
}
