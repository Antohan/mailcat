// Package platform — обвязка macOS: открытие файлов/ссылок через /usr/bin/open
// и файловое логирование slog. Прикладной логики здесь нет.
package platform

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"mailcat/internal/config"
)

// Open открывает путь (файл или URL) системным приложением macOS.
// Используется только по явному действию пользователя (SECURITY.md §4, §8).
func Open(path string) error {
	if err := openCmd(path).Run(); err != nil {
		return fmt.Errorf("не удалось открыть %s: %w", path, err)
	}
	return nil
}

// KeychainPassword читает пароль сервиса mailcat из Keychain macOS.
// Пароль не логируется и не попадает в ошибки (SECURITY.md §2); вывод команды
// возвращается только вызывающему. Приглашение и сохранение при первом
// запуске — этап 5 (PLAN.md).
func KeychainPassword() (string, error) {
	out, err := keychainCmd().Output()
	if err != nil {
		return "", fmt.Errorf("пароль не найден в Keychain (сервис mailcat): %w\n"+
			"добавьте его командой: security add-generic-password -a <логин> -s mailcat -w", err)
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

// StoreKeychainPassword записывает пароль сервиса mailcat в Keychain macOS:
// security add-generic-password -U обновляет существующую запись или создаёт
// новую (PLAN-ITER6 N-6). Пароля в аргументах нет — macOS запрашивает его
// скрыто на унаследованном терминале; через приложение и ошибки он не идёт
// (SECURITY.md §2). Вызывать только при свёрнутом TUI (tview.Suspend).
func StoreKeychainPassword(username string) error {
	if err := storeKeychainCmd(username).Run(); err != nil {
		return fmt.Errorf("запись пароля в Keychain (попробуйте вручную: security add-generic-password -a %s -s mailcat -U -w): %w", username, err)
	}
	return nil
}

// storeKeychainCmd собирает команду записи пароля (отдельно — для теста).
// Терминал наследуется: ввод пароля делает сама macOS, а не приложение.
func storeKeychainCmd(username string) *exec.Cmd {
	cmd := exec.Command("security", "add-generic-password", "-a", username, "-s", "mailcat", "-U", "-w") // #nosec G204 -- бинарник фиксирован, shell не используется
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd
}

// keychainCmd собирает команду чтения пароля (отдельно — для теста).
func keychainCmd() *exec.Cmd {
	return exec.Command("security", "find-generic-password", "-s", "mailcat", "-w")
}

// openCmd собирает команду /usr/bin/open path (отдельно — для теста).
func openCmd(path string) *exec.Cmd {
	return exec.Command("/usr/bin/open", path) // #nosec G204 -- бинарник фиксирован, shell не используется
}

// NewLogger возвращает slog-логгер, пишущий в файл path: каталог создаётся с
// правами 0700, файл — 0600 (SECURITY.md §6). Пустой path — логгер в никуда
// (io.Discard); closer в этом случае — заглушка.
//
// В лог не должны попадать секреты (пароли, токены) — SECURITY.md §2.
func NewLogger(path string) (*slog.Logger, func(), error) {
	if path == "" {
		noop := func() {}
		return slog.New(slog.NewTextHandler(io.Discard, nil)), noop, nil
	}
	path = config.ExpandHome(path)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, fmt.Errorf("каталог лога %s: %w", filepath.Dir(path), err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) // #nosec G304 -- путь лога из конфига пользователя
	if err != nil {
		return nil, nil, fmt.Errorf("файл лога %s: %w", path, err)
	}
	closer := func() { _ = f.Close() }
	return slog.New(slog.NewTextHandler(f, nil)), closer, nil
}

// CheckFilePerm предупреждает (возвращает строки-предупреждения), если файл
// доступен шире, чем 0600 (SECURITY.md §6). Каталог не проверяется: файл CA
// может лежать где угодно, права нужны только самому файлу.
func CheckFilePerm(path string) []string {
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm()&0o077 == 0 {
		return nil
	}
	return []string{fmt.Sprintf(
		"файл %s доступен другим пользователям (права %v) — выполните: chmod 600 %s",
		path, st.Mode().Perm(), path)}
}

// CheckFilePerms предупреждает (возвращает строки-предупреждения), если файл
// конфигурации или его каталог доступны шире, чем 0600/0700 (SECURITY.md §6).
func CheckFilePerms(path string) []string {
	var warns []string
	dir := filepath.Dir(path)
	if st, err := os.Stat(dir); err == nil && st.Mode().Perm()&0o077 != 0 {
		warns = append(warns, fmt.Sprintf(
			"каталог %s доступен другим пользователям (права %v) — выполните: chmod 700 %s",
			dir, st.Mode().Perm(), dir))
	}
	return append(warns, CheckFilePerm(path)...)
}
