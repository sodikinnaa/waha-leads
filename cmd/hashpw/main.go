// Command hashpw membuat hash bcrypt untuk ADMIN_PASSWORD_HASH.
//
//	go run ./cmd/hashpw
//
// Password dibaca dari stdin supaya tidak tersimpan di riwayat shell.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	fmt.Fprint(os.Stderr, "Password admin: ")
	pw, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && pw == "" {
		fmt.Fprintln(os.Stderr, "gagal membaca password:", err)
		os.Exit(1)
	}
	pw = strings.TrimRight(pw, "\r\n")
	if len(pw) < 10 {
		fmt.Fprintln(os.Stderr, "password minimal 10 karakter")
		os.Exit(1)
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(h))
}
