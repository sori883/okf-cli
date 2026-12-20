// Package okf は Open Knowledge Format v0.3 のバンドルを読み、検査し、書く。
// 時刻は呼び出し側が渡す。このパッケージは time.Now を呼ばない。
// ファイルはすべて os.Root を通して読み書きし、バンドルルートの外を読まない。
package okf
