package gosrc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// engine picks TLC plus the built-in search when a jar is configured, and
// the built-in search alone otherwise.
func engine() string {
	if os.Getenv("GOTLA_TLA2TOOLS") != "" || os.Getenv("GOTLA_TLC_DOWNLOAD") == "1" {
		return "both"
	}
	return "go"
}

func outcome(r *Report) string {
	if r.Violation == nil {
		if r.TLC == nil && !r.Native.Complete {
			return "not finished"
		}
		return "ok"
	}
	return string(r.Violation.Kind) + r.Violation.Subject + ": " + r.Violation.Message
}

// Every file in testdata starts with "// want: " and the expected outcome.
// With TLC available both engines run and must agree on the verdict, the
// length of the shortest counterexample and, for a pass, the state count.
func TestPrograms(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.go")
	if len(files) == 0 {
		t.Fatal("no test programs")
	}
	for _, file := range files {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".go"), func(t *testing.T) {
			t.Parallel()
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			first, _, _ := strings.Cut(string(src), "\n")
			want := strings.TrimPrefix(first, "// want: ")
			cfg := Config{Engine: engine(), OutDir: t.TempDir()}
			if strings.Contains(string(src), "\n// callers: 2\n") {
				cfg.Callers = 2
			}
			if strings.Contains(string(src), "\n// calls: 3\n") {
				cfg.Calls = 3
			}
			rep, err := Check([]string{file}, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if got := outcome(rep); !strings.HasPrefix(got, want) {
				t.Errorf("got %q, want %q", got, want)
				if rep.Violation != nil {
					t.Log("\n" + rep.Violation.Format(rep.Program))
				}
			}
		})
	}
}

var examples = map[string]string{
	"counter":            "data race on count: g1 writes at counter.go:15 while g2 reads at counter.go:14",
	"counter-fixed":      "ok",
	"boundedqueue":       "deadlock",
	"boundedqueue-fixed": "ok",
	"twophase":           "invariant: Atomic is false",
	"twophase-fixed":     "ok",
	"philosophers":       "deadlock",
	"philosophers-fixed": "ok",
	"ringbuffer":         "invariant: LengthMatches is false",
	"ringbuffer-fixed":   "ok",
}

func TestExamples(t *testing.T) {
	for name, want := range examples {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files, _ := filepath.Glob(filepath.Join("..", "..", "examples", "check", name, "*.go"))
			rep, err := Check(files, Config{Engine: engine(), OutDir: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if got := outcome(rep); !strings.HasPrefix(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

func TestUnsupportedGoIsRejectedWithItsPosition(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"the clock":  "package main\n\nimport \"time\"\n\nfunc main() { _ = time.Now() }\n",
		"reflection": "package main\n\nimport \"reflect\"\n\nfunc main() { _ = reflect.TypeOf(1) }\n",
		"math":       "package main\n\nimport \"math\"\n\nfunc main() { _ = math.Sqrt(2) }\n",
		"an import":  "package main\n\nimport \"os\"\n\nfunc main() { os.Exit(1) }\n",
		"a file":     "package main\n\nimport \"os\"\n\nfunc main() { _, _ = os.ReadFile(\"x\") }\n",
	}
	for name, src := range cases {
		file := filepath.Join(dir, "x.go")
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Check([]string{file}, Config{Engine: "go", OutDir: dir})
		u, ok := err.(*Unsupported)
		if !ok {
			t.Errorf("%s: got %v, want an Unsupported error", name, err)
			continue
		}
		if u.Pos.Line == 0 || !strings.HasPrefix(u.Error(), "x.go:") {
			t.Errorf("%s: the error does not say where: %v", name, u)
		}
	}
}

// The two engines agreeing is only worth something if a wrong translation
// would make them disagree. Each mutation breaks the TLA+ in one place and
// must be caught.
func TestADamagedModuleIsNoticed(t *testing.T) {
	if engine() != "both" {
		t.Skip("needs TLC: set GOTLA_TLA2TOOLS or GOTLA_TLC_DOWNLOAD=1")
	}
	mutations := []struct{ name, file, old, new string }{
		{"a lock that never blocks", "counter-fixed/counter.go", "/\\ mu = FALSE\n", "/\\ TRUE\n"},
		{"a Wait that returns early", "counter-fixed/counter.go", "Deref(f.wg) = 0", "Deref(f.wg) >= 0"},
		{"a store of the wrong value", "counter-fixed/counter.go", "count' = (f.v + 1)", "count' = (f.v + 2)"},
		{"a signal that wakes nobody", "boundedqueue-fixed/queue.go", "!.waiters = <<>>", "!.waiters = @"},
		{"a receive that drops nothing", "twophase-fixed/twophase.go", "].buf = Tail(@)", "].buf = @"},
		{"an unlock that keeps the lock", "philosophers-fixed/philosophers.go", "![f.second + 1] = FALSE]", "![f.second + 1] = TRUE]"},
	}
	defer func() { mutateModule = nil }()
	for _, mu := range mutations {
		applied := false
		mutateModule = func(s string) string {
			applied = strings.Contains(s, mu.old)
			return strings.Replace(s, mu.old, mu.new, 1)
		}
		_, err := Check([]string{filepath.Join("..", "..", "examples", "check", mu.file)}, Config{Engine: "both", OutDir: t.TempDir()})
		if !applied {
			t.Errorf("%s: the text to damage is not in the module", mu.name)
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "disagree") {
			t.Errorf("%s: the damage went unnoticed (err = %v)", mu.name, err)
		}
	}
}

// A program can be split over the packages of its module; gotlaplus follows
// the imports and translates those packages too.
func TestOtherPackagesOfTheModule(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		t.Helper()
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/shop\n\ngo 1.23\n")
	write("stock/stock.go", `package stock

import "sync"

var (
	mu    sync.Mutex
	Items = map[string]int{"apple": 1}
)

// Take removes one item if there is one. The check and the update are in
// separate critical sections.
func Take(name string) bool {
	mu.Lock()
	have := Items[name] > 0
	mu.Unlock()
	if !have {
		return false
	}
	mu.Lock()
	Items[name]--
	mu.Unlock()
	return true
}
`)
	write("main.go", `package main

import (
	"sync"

	"example.com/shop/stock"
)

func main() {
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			stock.Take("apple")
		}()
	}
	wg.Wait()
	if stock.Items["apple"] < 0 {
		panic("sold more than there was")
	}
}
`)
	rep, err := Check([]string{filepath.Join(dir, "main.go")}, Config{Engine: engine(), OutDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if got := outcome(rep); got != "panic: sold more than there was" {
		t.Errorf("got %q", got)
	}
}

// examples/check/realbugs holds concurrency bugs that open-source projects
// found and fixed, each as two plain Go programs: bug, as the code was, and
// fixed, with the upstream fix. Each main.go says what to expect on its
// "// want: " line.
func TestRealBugs(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("..", "..", "examples", "check", "realbugs", "*", "*", "main.go"))
	if len(files) == 0 {
		t.Fatal("no real-bug programs")
	}
	for _, file := range files {
		name := filepath.Base(filepath.Dir(filepath.Dir(file))) + "/" + filepath.Base(filepath.Dir(file))
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			_, rest, found := strings.Cut(string(src), "\n// want: ")
			if !found {
				t.Fatal("no // want: line")
			}
			want, _, _ := strings.Cut(rest, "\n")
			rep, err := Check([]string{file}, Config{Engine: engine(), OutDir: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if got := outcome(rep); !strings.HasPrefix(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}
