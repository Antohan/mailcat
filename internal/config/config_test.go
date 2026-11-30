package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func contains(s, sub string) bool { return strings.Contains(s, sub) }

// TestDefaults: пустой TOML-файл -> все значения по умолчанию из config.example.toml.
func TestDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.PageSize != 50 {
		t.Errorf("PageSize = %d, хочу 50", cfg.PageSize)
	}
	if cfg.MaxAttachmentMB != 100 {
		t.Errorf("MaxAttachmentMB = %d, хочу 100", cfg.MaxAttachmentMB)
	}
	if cfg.UI.Language != "ru" {
		t.Errorf("UI.Language = %q, хочу ru", cfg.UI.Language)
	}
	if !cfg.Notify.Enabled {
		t.Error("Notify.Enabled = false, хочу true")
	}
	if cfg.Notify.IntervalSec != 60 {
		t.Errorf("Notify.IntervalSec = %d, хочу 60", cfg.Notify.IntervalSec)
	}
	if cfg.Notify.MinImportance != "normal" {
		t.Errorf("Notify.MinImportance = %q, хочу normal", cfg.Notify.MinImportance)
	}
	if cfg.Notify.OnlyExternal {
		t.Error("Notify.OnlyExternal = true, хочу false")
	}
	if !cfg.Notify.ShowSubject {
		t.Error("Notify.ShowSubject = false, хочу true")
	}
	if !cfg.Notify.Sound {
		t.Error("Notify.Sound = false, хочу true")
	}
	if cfg.Log.File != "" {
		t.Errorf("Log.File = %q, хочу пусто (не логировать)", cfg.Log.File)
	}
}

// TestLoadExample: реальный config.example.toml из корня репозитория читается
// и даёт ожидаемые значения.
func TestLoadExample(t *testing.T) {
	cfg, err := Load("../../config.example.toml")
	if err != nil {
		t.Fatalf("Load(config.example.toml): %v", err)
	}
	if cfg.Server != "https://mail.company.example" {
		t.Errorf("Server = %q", cfg.Server)
	}
	if cfg.Username != `COMPANY\ivanov` {
		t.Errorf("Username = %q", cfg.Username)
	}
	if cfg.CAPath != "~/.config/mailcat/company-root-ca.pem" {
		t.Errorf("CAPath = %q", cfg.CAPath)
	}
	if len(cfg.OrgDomains) != 2 || cfg.OrgDomains[0] != "company.example" || cfg.OrgDomains[1] != "company.example.ru" {
		t.Errorf("OrgDomains = %v, хочу [company.example company.example.ru]", cfg.OrgDomains)
	}
	if cfg.PageSize != 50 || cfg.MaxAttachmentMB != 100 {
		t.Errorf("PageSize/MaxAttachmentMB = %d/%d", cfg.PageSize, cfg.MaxAttachmentMB)
	}
	if cfg.Notify.IntervalSec != 60 {
		t.Errorf("Notify.IntervalSec = %d", cfg.Notify.IntervalSec)
	}
	if cfg.Log.File != "~/.local/state/mailcat/mailcat.log" {
		t.Errorf("Log.File = %q", cfg.Log.File)
	}
}

// TestInternalDomains: org_domains (список) приоритетнее org_domain;
// без списка работает старое поле; пустые элементы отбрасываются,
// регистр нормализуется.
func TestInternalDomains(t *testing.T) {
	cfg := Defaults()
	cfg.OrgDomains = []string{" PTsecurity.COM ", "", "ptsecurity.ru"}
	if got := cfg.InternalDomains(); len(got) != 2 || got[0] != "ptsecurity.com" || got[1] != "ptsecurity.ru" {
		t.Errorf("InternalDomains() = %v, хочу [ptsecurity.com ptsecurity.ru]", got)
	}

	cfg = Defaults()
	cfg.OrgDomain = "Company.Example"
	if got := cfg.InternalDomains(); len(got) != 1 || got[0] != "company.example" {
		t.Errorf("InternalDomains() fallback = %v, хочу [company.example]", got)
	}

	cfg = Defaults()
	if got := cfg.InternalDomains(); len(got) != 0 {
		t.Errorf("InternalDomains() без доменов = %v, хочу пусто", got)
	}
}

// TestInvalidTOML: битый синтаксис -> понятная ошибка со словом TOML.
func TestInvalidTOML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("server = \"https://x\nbroken =="), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil {
		t.Fatal("ожидал ошибку, получил nil")
	}
	if !contains(err.Error(), "TOML") {
		t.Errorf("ошибка без упоминания TOML: %v", err)
	}
}

// TestMissingFile: нет файла -> ошибка содержит путь.
func TestMissingFile(t *testing.T) {
	_, err := Load("/no/such/mailcat-config.toml")
	if err == nil {
		t.Fatal("ожидал ошибку, получил nil")
	}
	if !contains(err.Error(), "/no/such/mailcat-config.toml") {
		t.Errorf("ошибка без пути к конфигу: %v", err)
	}
}

// TestLoadUnknownKey: опечатка в ключе -> ошибка с именем ключа и подсказкой
// на config.example.toml, а не молчаливое игнорирование (C-2).
func TestLoadUnknownKey(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"корневой ключ", "org_domins = [\"company.example\"]\n", "org_domins"},
		{"ключ секции", "[ui]\nlangauge = \"ru\"\n", "ui.langauge"},
		{"неизвестная таблица", "[foo]\nbar = 1\n", "foo"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path)
			if err == nil {
				t.Fatal("ожидал ошибку, получил nil")
			}
			if !contains(err.Error(), tc.want) {
				t.Errorf("ошибка %q не называет ключ %q", err.Error(), tc.want)
			}
			if !contains(err.Error(), "config.example.toml") {
				t.Errorf("ошибка без подсказки на config.example.toml: %v", err)
			}
		})
	}
}

// TestLoadLegacyOrgDomain: прежний ключ org_domain — допустимый, не опечатка.
func TestLoadLegacyOrgDomain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("org_domain = \"company.example\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.InternalDomains(); len(got) != 1 || got[0] != "company.example" {
		t.Errorf("InternalDomains() = %v", got)
	}
}

// TestSaveRoundTrip: Load → Save → Load даёт тот же конфиг; файл 0600,
// каталог 0700, первой строкой — отметка «управляется mailcat», org_domain
// переписан в org_domains, временных файлов не осталось.
func TestSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.toml")
	text := "server = \"https://mail.company.example\"\n" +
		"username = 'COMPANY\\ivanov'\n" +
		"page_size = 25\n" +
		"org_domain = \"company.example\"\n\n" +
		"[ui]\ntheme = \"dark\"\n"
	if err := os.WriteFile(src, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(src)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	outDir := filepath.Join(dir, "sub")
	dst := filepath.Join(outDir, "config.toml")
	if err := Save(dst, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("права файла %o, хочу 600", perm)
	}
	dinfo, err := os.Stat(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := dinfo.Mode().Perm(); perm != 0o700 {
		t.Errorf("права каталога %o, хочу 700", perm)
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("в каталоге %d файлов, хочу 1 (временный не удалён)", len(entries))
	}
	raw, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), "# Файл управляется mailcat") {
		t.Errorf("первая строка без отметки «управляется mailcat»: %q", string(raw[:40]))
	}
	if strings.Contains(string(raw), "org_domain =") || !strings.Contains(string(raw), "org_domains = [\"company.example\"]") {
		t.Errorf("org_domain не переписан в org_domains:\n%s", raw)
	}

	got, err := Load(dst)
	if err != nil {
		t.Fatalf("повторный Load: %v", err)
	}
	if domains := got.InternalDomains(); len(domains) != 1 || domains[0] != "company.example" {
		t.Errorf("InternalDomains() = %v", domains)
	}
	if got.PageSize != 25 || got.UI.Theme != "dark" {
		t.Errorf("после загрузки page_size=%d theme=%q", got.PageSize, got.UI.Theme)
	}
	// Сравниваем канонические записи: nil- и пустые срезы кодируются одинаково.
	dst2 := filepath.Join(dir, "again.toml")
	if err := Save(dst2, got); err != nil {
		t.Fatalf("повторный Save: %v", err)
	}
	raw2, err := os.ReadFile(dst2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, raw2) {
		t.Errorf("Load → Save → Load → Save разошёлся:\n--- %s\n+++ %s", raw, raw2)
	}
}

// TestSaveInvalid: невалидный конфиг не пишется, прежний файл не тронут,
// временного файла не осталось.
func TestSaveInvalid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	old := "server = \"https://old.example\"\nusername = \"user\"\n"
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	err := Save(path, Defaults()) // без server невалиден
	if err == nil {
		t.Fatal("Save: ждал ошибку валидации")
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("ошибка без пути: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != old {
		t.Errorf("прежний файл изменён: %q", raw)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("в каталоге %d файлов, хочу 1 (временный не удалён)", len(entries))
	}
}

// TestLoadHiddenFolders: [ui] hidden_folders читается списком (iter2 UI-1:
// техпапки, которые пользователь хочет скрыть полностью).
func TestLoadHiddenFolders(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	toml := "server = \"https://mail.example\"\nusername = 'COMPANY\\ivanov'\n\n[ui]\nhidden_folders = [\"Спам\", \"Опции\"]\n"
	if err := os.WriteFile(path, []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.UI.HiddenFolders) != 2 || cfg.UI.HiddenFolders[0] != "Спам" || cfg.UI.HiddenFolders[1] != "Опции" {
		t.Errorf("UI.HiddenFolders = %v, хочу [Спам Опции]", cfg.UI.HiddenFolders)
	}
}

// TestValidate: таблица некорректных значений -> ошибки на русском.
func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*Config)
		want string
	}{
		{"пустой server", func(c *Config) { c.Server = "" }, "server"},
		{"server с userinfo", func(c *Config) {
			c.Server = "https://ivanov:secret@corp.example"
		}, "учётные данные"},
		{"пустой username", func(c *Config) { c.Username = "" }, "username"},
		{"server не https", func(c *Config) { c.Server = "http://mail.example" }, "https"},
		{"page_size ноль", func(c *Config) { c.PageSize = 0 }, "page_size"},
		{"page_size 501", func(c *Config) { c.PageSize = 501 }, "page_size"},
		{"max_attachment_mb ноль", func(c *Config) { c.MaxAttachmentMB = 0 }, "max_attachment_mb"},
		{"max_attachment_mb 381", func(c *Config) { c.MaxAttachmentMB = 381 }, "max_attachment_mb"},
		{"interval_sec меньше 30", func(c *Config) { c.Notify.IntervalSec = 10 }, "interval_sec"},
		{"min_importance мусор", func(c *Config) { c.Notify.MinImportance = "urgent" }, "min_importance"},
		{"language не ru", func(c *Config) { c.UI.Language = "en" }, "language"},
		{"theme мусор", func(c *Config) { c.UI.Theme = "sepia" }, "theme"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Defaults()
			cfg.Server = "https://mail.example"
			cfg.Username = `COMPANY\ivanov`
			tc.mut(cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("ожидал ошибку с %q, получил nil", tc.want)
			}
			if !contains(err.Error(), tc.want) {
				t.Errorf("ошибка %q не упоминает %q", err.Error(), tc.want)
			}
		})
	}
}

// TestValidateNoCredentialsInError: учётные данные из server не попадают в
// текст ошибки ни при проверке схемы, ни при ошибке разбора URL (§2).
func TestValidateNoCredentialsInError(t *testing.T) {
	for _, server := range []string{
		"http://ivanov:secret@corp.example",
		"https://ivanov:secret@ho st",
		"ivanov:secret@corp.example",
	} {
		cfg := Defaults()
		cfg.Username = `COMPANY\ivanov`
		cfg.Server = server
		err := cfg.Validate()
		if err == nil {
			t.Fatalf("%s: ожидал ошибку", server)
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("ошибка раскрывает пароль: %v", err)
		}
	}
}

// TestSaveDefaultDirPerms: каталог конфига по умолчанию, заранее созданный с
// 0755, после Save — 0700 (SECURITY.md §6).
func TestSaveDefaultDirPerms(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := DefaultPath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := Defaults()
	cfg.Server = "https://mail.company.example"
	cfg.Username = `COMPANY\ivanov`
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o700 {
		t.Errorf("права каталога %o, хочу 700", perm)
	}
}

// TestValidateOK: валидный конфиг проходит без ошибок; границы включительно.
func TestValidateOK(t *testing.T) {
	cfg := Defaults()
	cfg.Server = "https://mail.company.example"
	cfg.Username = `COMPANY\ivanov`
	cfg.OrgDomain = "company.example"
	cfg.PageSize = 500
	cfg.MaxAttachmentMB = 380
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

// TestExpandHome: ~ раскрывается в $HOME, обычный путь не меняется.
func TestExpandHome(t *testing.T) {
	t.Setenv("HOME", "/home/tester")
	if got := ExpandHome("~/conf.toml"); got != "/home/tester/conf.toml" {
		t.Errorf("ExpandHome(~/conf.toml) = %q", got)
	}
	if got := ExpandHome("/abs/conf.toml"); got != "/abs/conf.toml" {
		t.Errorf("ExpandHome(/abs/conf.toml) = %q", got)
	}
	if got := ExpandHome(""); got != "" {
		t.Errorf("ExpandHome(\"\") = %q, хочу пусто", got)
	}
}

// TestDefaultPath: путь по умолчанию внутри ~/.config/mailcat/.
func TestDefaultPath(t *testing.T) {
	t.Setenv("HOME", "/home/tester")
	if got := DefaultPath(); got != "/home/tester/.config/mailcat/config.toml" {
		t.Errorf("DefaultPath() = %q", got)
	}
}
