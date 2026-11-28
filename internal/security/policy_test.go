package security

// Тесты-сторожа механических правил проекта (AGENTS.md, SECURITY.md).
// Они не проверяют поведение кода, а не дают нарушить whitelist операций EWS,
// TLS, зависимости и границы пакетов незаметно: `go test ./...` падает с
// русским сообщением, объясняющим, какое правило нарушено.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// forbiddenEWSOps — операции, которых не должно быть даже в исходниках:
// mailcat читает и делает ровно две записи (AGENTS.md, правило 1).
var forbiddenEWSOps = []string{
	"CreateItem", "SendItem", "MoveItem", "CopyItem", "MarkAsRead",
	"CreateFolder", "UpdateFolder", "DeleteFolder", "MoveFolder", "CopyFolder",
	"CreateAttachment", "DeleteAttachment",
}

// allowedWriteEWSOps — единственные операции записи из правила 1:
// UpdateItem с SetItemField (признак прочитанности) и DeleteItem.
var allowedWriteEWSOps = []string{"UpdateItem", "DeleteItem", "SetItemField"}

// allowedDeleteType — единственное допустимое значение DeleteType
// (AGENTS.md, правило 1; EWS-REFERENCE.md §13).
const allowedDeleteType = "MoveToDeletedItems"

// forbiddenDeleteTypes — значения DeleteType, кроме allowedDeleteType
// (AGENTS.md, правило 1).
var forbiddenDeleteTypes = []string{"HardDelete", "SoftDelete"}

// deleteTypeViolation возвращает описание нарушения правила 1 или "":
// запрещённое значение (HardDelete/SoftDelete) в любом литерале и любое
// значение DeleteType, кроме MoveToDeletedItems, — и XML-атрибут
// (DeleteType="…"), и поле структуры запроса (DeleteType: "…").
func deleteTypeViolation(s string) string {
	for _, dt := range forbiddenDeleteTypes {
		if strings.Contains(s, dt) {
			return fmt.Sprintf("значение DeleteType %q — допустим только %s (AGENTS.md, правило 1)", dt, allowedDeleteType)
		}
	}
	for _, sep := range []string{"DeleteType=", "DeleteType:"} {
		rest := s
		for {
			i := strings.Index(rest, sep)
			if i < 0 {
				break
			}
			rest = strings.TrimLeft(rest[i+len(sep):], " \t")
			if rest == "" {
				break
			}
			quote := rest[0]
			if quote != '"' && quote != '\'' {
				continue // значение не строка — поле структуры ловится в AST
			}
			body := rest[1:]
			j := strings.IndexByte(body, quote)
			if j < 0 {
				break
			}
			if v := body[:j]; v != allowedDeleteType {
				return fmt.Sprintf("значение DeleteType %q — допустим только %s (AGENTS.md, правило 1)", v, allowedDeleteType)
			}
			rest = body[j+1:]
		}
	}
	return ""
}

// allowedModules — одобренные прямые зависимости (AGENTS.md, таблица).
var allowedModules = []string{
	"github.com/rivo/tview",
	"github.com/gdamore/tcell/v2",
	"github.com/Azure/go-ntlmssp",
	"github.com/k3a/html2text",
	"golang.org/x/net",
	"github.com/BurntSushi/toml",
	"github.com/jhillyerd/enmime",
}

// importBoundaries — пакеты, которым разрешено тянуть чувствительные
// зависимости; ключ — импорт, значение — разрешённые каталоги.
var importBoundaries = map[string][]string{
	"net/http":                    {"internal/ews"},
	"crypto/tls":                  {"internal/ews"},
	"os/exec":                     {"internal/platform", "cmd/mailcat"},
	"github.com/rivo/tview":       {"internal/ui"},
	"github.com/Azure/go-ntlmssp": {"internal/ews"},
}

func TestReadOnlyEWSOperations(t *testing.T) {
	root := repoRoot(t)
	seen := map[string]bool{}
	for _, path := range sourceFiles(t, root, false) {
		rel := relToRoot(root, path)
		f := parsedFile(t, path)
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			for _, op := range forbiddenEWSOps {
				if !strings.Contains(s, op) {
					continue
				}
				key := rel + ":" + op
				if seen[key] {
					continue
				}
				seen[key] = true
				t.Errorf("%s: EWS-операция %q вне whitelist правила 1 (AGENTS.md)", rel, op)
			}
			return true
		})
	}

	testdata := filepath.Join(root, "internal", "ews", "testdata")
	entries, err := os.ReadDir(testdata)
	if err != nil {
		t.Fatalf("чтение testdata: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(testdata, e.Name()))
		if err != nil {
			t.Fatalf("чтение %s: %v", e.Name(), err)
		}
		for _, op := range forbiddenEWSOps {
			if strings.Contains(string(data), op) {
				t.Errorf("internal/ews/testdata/%s: EWS-операция %q вне whitelist правила 1 (AGENTS.md)", e.Name(), op)
			}
		}
		if msg := deleteTypeViolation(string(data)); msg != "" {
			t.Errorf("internal/ews/testdata/%s: %s", e.Name(), msg)
		}
	}
}

// TestWriteEWSOperationsAreExplicit проверяет исключение из read-only:
// из операций записи в коде допустимы только UpdateItem, DeleteItem и
// SetItemField, причём только в internal/ews; DeleteType принимает только
// MoveToDeletedItems — во всех пакетах.
// shortcut: проверяется имя операции, не FieldURI — ограничение
// message:IsRead закрепляет golden-тест W-3.
func TestWriteEWSOperationsAreExplicit(t *testing.T) {
	root := repoRoot(t)
	allOps := append(slices.Clone(forbiddenEWSOps), allowedWriteEWSOps...)
	for _, path := range sourceFiles(t, root, false) {
		rel := relToRoot(root, path)
		inEWS := strings.HasPrefix(rel, "internal/ews/")
		f := parsedFile(t, path)
		ast.Inspect(f, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.KeyValueExpr:
				// Поле DeleteType структуры запроса — значение по белому
				// списку, независимо от пакета.
				if id, ok := node.Key.(*ast.Ident); ok && id.Name == "DeleteType" {
					lit, ok := node.Value.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						// Не литерал — белый список не проверить, значит запрет.
						t.Errorf("%s: значение DeleteType задано не литералом — допустим только %s (AGENTS.md, правило 1)", rel, allowedDeleteType)
					} else if msg := deleteTypeViolation("DeleteType: " + lit.Value); msg != "" {
						t.Errorf("%s: %s", rel, msg)
					}
				}
			case *ast.BasicLit:
				if node.Kind != token.STRING {
					return true
				}
				s, err := strconv.Unquote(node.Value)
				if err != nil {
					return true
				}
				for _, op := range allOps {
					if !strings.Contains(s, op) {
						continue
					}
					switch {
					case !slices.Contains(allowedWriteEWSOps, op):
						t.Errorf("%s: операция записи %q вне whitelist правила 1 (AGENTS.md)", rel, op)
					case !inEWS:
						t.Errorf("%s: операция записи %q допустима только в internal/ews (AGENTS.md, правило 1)", rel, op)
					}
				}
				// DeleteType — во всех пакетах, до выхода по inEWS.
				if msg := deleteTypeViolation(s); msg != "" {
					t.Errorf("%s: %s", rel, msg)
				}
			}
			return true
		})
	}
}

// TestDeleteTypeViolation — таблица белого списка DeleteType: запрещённые
// значения, XML-атрибут и поле структуры с иным значением — нарушение;
// MoveToDeletedItems — нет.
func TestDeleteTypeViolation(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    string
		want bool
	}{
		{"HardDelete в литерале", "HardDelete", true},
		{"SoftDelete в литерале", "SoftDelete", true},
		{`XML DeleteType="SoftDelete"`, `DeleteType="SoftDelete"`, true},
		{"XML в одинарных кавычках", "DeleteType='SoftDelete'", true},
		{"второе вхождение", `DeleteType="MoveToDeletedItems" DeleteType="DeleteAll"`, true},
		{"поле структуры с иным значением", `DeleteType: "DeleteAll"`, true},
		{"MoveToDeletedItems", "MoveToDeletedItems", false},
		{`XML DeleteType="MoveToDeletedItems"`, `DeleteType="MoveToDeletedItems"`, false},
		{"поле структуры MoveToDeletedItems", `DeleteType: "MoveToDeletedItems"`, false},
	} {
		if got := deleteTypeViolation(tc.s) != ""; got != tc.want {
			t.Errorf("%s: deleteTypeViolation(%q) = %v, хотим %v", tc.name, tc.s, got, tc.want)
		}
	}
}

// TestEWSSkillMatchesReference держит шаблоны скилла в согласии со
// справочником: три расхождения ниже проверены на живом Exchange 2019 и
// дают HTTP 500 / ErrorInvalidOperation (EWS-REFERENCE.md §5, §6, §8).
func TestEWSSkillMatchesReference(t *testing.T) {
	path := filepath.Join(repoRoot(t), ".opencode", "skills", "ews-reference", "SKILL.md")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("чтение скилла ews-reference: %v", err)
	}
	for _, block := range fencedBlocks(string(data)) {
		if strings.Contains(block, `BodyType="Best"`) {
			t.Errorf("скилл ews-reference: BodyType=\"Best\" — живой Exchange 2019 отвечает HTTP 500 (EWS-REFERENCE.md §6)")
		}
		parts := strings.Split(block, "<t:AdditionalProperties>")
		for _, part := range parts[1:] {
			if end := strings.Index(part, "</t:AdditionalProperties>"); end >= 0 {
				part = part[:end]
			}
			if strings.Contains(part, "item:IsRead") {
				t.Errorf("скилл ews-reference: item:IsRead в AdditionalProperties — HTTP 500 (EWS-REFERENCE.md §5)")
			}
		}
		if strings.Contains(block, "<m:CalendarView") && strings.Contains(block, "SortOrder") {
			t.Errorf("скилл ews-reference: SortOrder вместе с CalendarView — ErrorInvalidOperation (EWS-REFERENCE.md §8)")
		}
	}
}

// fencedBlocks возвращает содержимое ```-блоков markdown-файла.
func fencedBlocks(md string) []string {
	var blocks []string
	var cur strings.Builder
	in := false
	for _, line := range strings.Split(md, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			if in {
				blocks = append(blocks, cur.String())
				cur.Reset()
			}
			in = !in
			continue
		}
		if in {
			cur.WriteString(line)
			cur.WriteString("\n")
		}
	}
	return blocks
}

func TestNoInsecureSkipVerify(t *testing.T) {
	root := repoRoot(t)
	for _, path := range sourceFiles(t, root, false) {
		f := parsedFile(t, path)
		ast.Inspect(f, func(n ast.Node) bool {
			ident, ok := n.(*ast.Ident)
			if ok && ident.Name == "InsecureSkipVerify" {
				t.Errorf("%s: InsecureSkipVerify запрещён даже для отладки (SECURITY.md §1)", relToRoot(root, path))
			}
			return true
		})
	}
}

func TestDependenciesAreApproved(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "go.mod"))
	if err != nil {
		t.Fatalf("чтение go.mod: %v", err)
	}
	for _, mod := range directRequires(string(data)) {
		if !slices.Contains(allowedModules, mod) {
			t.Errorf("go.mod: новая зависимость %q — сначала спроси пользователя (AGENTS.md, правило 6)", mod)
		}
	}
}

func TestDirectRequires(t *testing.T) {
	gomod := `module mailcat

go 1.26.0

require github.com/Azure/go-ntlmssp v0.1.1

require (
	github.com/rivo/tview v0.42.0
	golang.org/x/net v0.62.0 // indirect
)

require github.com/BurntSushi/toml v1.6.0 // indirect
`
	want := []string{"github.com/Azure/go-ntlmssp", "github.com/rivo/tview"}
	if got := directRequires(gomod); !slices.Equal(got, want) {
		t.Fatalf("directRequires = %v, хотим %v", got, want)
	}
}

func TestImportBoundaries(t *testing.T) {
	root := repoRoot(t)
	for _, path := range sourceFiles(t, root, false) {
		rel := relToRoot(root, path)
		f := parsedFile(t, path)
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			allowedDirs, restricted := importBoundaries[p]
			if !restricted {
				continue
			}
			allowedHere := false
			for _, dir := range allowedDirs {
				if rel == dir || strings.HasPrefix(rel, dir+"/") {
					allowedHere = true
					break
				}
			}
			if !allowedHere {
				t.Errorf("%s: импорт %q разрешён только в %s (SECURITY.md §4.5, §7)",
					rel, p, strings.Join(allowedDirs, ", "))
			}
		}
	}
}

func TestNoPasswordInConfig(t *testing.T) {
	root := repoRoot(t)

	examplePath := filepath.Join(root, "config.example.toml")
	data, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("чтение config.example.toml: %v", err)
	}
	for i, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key := strings.TrimSpace(strings.SplitN(trimmed, "=", 2)[0])
		if strings.EqualFold(key, "password") {
			t.Errorf("config.example.toml:%d: пароль хранится только в Keychain (SECURITY.md §2)", i+1)
		}
	}

	for _, path := range sourceFiles(t, root, false) {
		rel := relToRoot(root, path)
		if !strings.HasPrefix(rel, "internal/config/") {
			continue
		}
		f := parsedFile(t, path)
		ast.Inspect(f, func(n ast.Node) bool {
			st, ok := n.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range st.Fields.List {
				for _, name := range field.Names {
					if strings.Contains(strings.ToLower(name.Name), "password") {
						t.Errorf("%s: поле %s — пароль хранится только в Keychain (SECURITY.md §2)", rel, name.Name)
					}
				}
				if field.Tag == nil {
					continue
				}
				tag, err := strconv.Unquote(field.Tag.Value)
				if err == nil && strings.Contains(strings.ToLower(tag), "password") {
					t.Errorf("%s: toml-тег %q — пароль хранится только в Keychain (SECURITY.md §2)", rel, tag)
				}
			}
			return true
		})
	}
}

// directRequires возвращает прямые зависимости из go.mod, пропуская
// // indirect: косвенные пакеты тянут одобренные библиотеки, их не проверяем.
func directRequires(gomod string) []string {
	var mods []string
	inBlock := false
	for _, raw := range strings.Split(gomod, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "require ("):
			inBlock = true
			continue
		case inBlock && line == ")":
			inBlock = false
			continue
		}
		if line == "" || strings.HasPrefix(line, "//") || strings.Contains(line, "// indirect") {
			continue
		}
		fields := strings.Fields(line)
		switch {
		case inBlock && len(fields) > 0:
			mods = append(mods, fields[0])
		case strings.HasPrefix(line, "require ") && len(fields) > 1:
			mods = append(mods, fields[1])
		}
	}
	return mods
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("не удалось определить путь к policy_test.go")
	}
	// internal/security/policy_test.go → корень модуля.
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}

func relToRoot(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

// sourceFiles обходит Go-файлы репозитория, пропуская служебные каталоги.
func sourceFiles(t *testing.T, root string, withTests bool) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "vendor", "testdata", ".opencode":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if !withTests && strings.HasSuffix(path, "_test.go") {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		t.Fatalf("обход репозитория: %v", err)
	}
	slices.Sort(files)
	return files
}

func parsedFile(t *testing.T, path string) *ast.File {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("разбор %s: %v", path, err)
	}
	return f
}
