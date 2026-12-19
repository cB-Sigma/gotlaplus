package tla

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type backend int

const (
	backendNative backend = iota
	backendTLC
	backendBoth
)

// WithTLC checks the model with TLC instead of the native engine. gotlaplus
// first runs the model natively to record what every goroutine does, writes
// that as a TLA+ module together with TLA+ definitions of the primitives, and
// has TLC explore the interleavings. TLC's counterexample is mapped back to
// the same Go trace the native engine prints.
//
// This mode needs Java and tla2tools.jar; see TLCJar. The environment
// variable GOTLA_BACKEND=native|tlc|both overrides the option.
func WithTLC() Option { return func(c *config) { c.backend = backendTLC } }

// CrossCheck runs both engines and fails if they disagree on the verdict, on
// the length of the shortest counterexample, or on the number of distinct
// states.
func CrossCheck() Option { return func(c *config) { c.backend = backendBoth } }

// TLCJar gives the path to tla2tools.jar. Without it gotlaplus looks at the
// GOTLA_TLA2TOOLS environment variable, then in its cache directory, and
// downloads a pinned release there only if GOTLA_TLC_DOWNLOAD=1 is set.
func TLCJar(path string) Option { return func(c *config) { c.jar = path } }

// TLCTimeout bounds how long TLC may run (default 10 minutes).
func TLCTimeout(d time.Duration) Option { return func(c *config) { c.tlcTimeout = d } }

// ExportTo keeps the generated .tla and .cfg files in dir instead of a
// temporary directory. The GOTLA_TLA_DIR environment variable does the same.
func ExportTo(dir string) Option { return func(c *config) { c.exportDir = dir } }

// SpecName sets the TLA+ module name (default: the test's name, or "Model").
func SpecName(name string) Option { return func(c *config) { c.specName = sanitizeName(name) } }

func sanitizeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	name := b.String()
	if name == "" || !(name[0] >= 'a' && name[0] <= 'z' || name[0] >= 'A' && name[0] <= 'Z') {
		name = "Model_" + name
	}
	return name
}

// TLCRun reports what TLC did, when it was used.
type TLCRun struct {
	// DistinctStates and GeneratedStates are TLC's own counts.
	DistinctStates  int
	GeneratedStates int
	// Violated is the property TLC reported ("NoFailure", "Invariants",
	// "Deadlock"), or empty.
	Violated string
	// TraceLength is the number of steps in TLC's counterexample.
	TraceLength int
	// Dir holds the generated files if they were kept.
	Dir    string
	Output string
}

// Export runs the model natively and returns it as a TLA+ module and TLC
// configuration, for checking with TLC yourself.
func Export(model func(), opts ...Option) (*Spec, error) {
	c := newConfig(opts)
	spec, res := c.export(model)
	if res.Err != nil {
		return nil, res.Err
	}
	return spec, nil
}

func (c *config) export(model func()) (*Spec, *Result) {
	c.rec = newRecorder()
	native := c.explore(model)
	rec := c.rec
	c.rec = nil
	if native.Err != nil {
		return nil, native
	}
	if native.Truncated != "" {
		native.Err = fmt.Errorf("the model can only be exported to TLA+ after a complete native search, but the search %s", native.Truncated)
		return nil, native
	}
	name := c.specName
	if name == "" {
		name = "Model"
	}
	spec := rec.emit(name, !c.ignoreDeadlock)
	if mutateSpec != nil {
		spec.TLA = mutateSpec(spec.TLA)
	}
	return spec, native
}

// mutateSpec lets tests break the exported semantics on purpose, to check
// that a disagreement between the engines is actually detected.
var mutateSpec func(string) string

const (
	tlcVersion = "1.7.4"
	tlcURL     = "https://github.com/tlaplus/tlaplus/releases/download/v1.7.4/tla2tools.jar"
	tlcSHA256  = "936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88"
)

func cachedJar() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "gotlaplus", "tla2tools-"+tlcVersion+".jar"), nil
}

func (c *config) findJar() (string, error) {
	if c.jar != "" {
		if _, err := os.Stat(c.jar); err != nil {
			return "", fmt.Errorf("tla2tools.jar not found at %s (from tla.TLCJar): %v", c.jar, err)
		}
		return c.jar, nil
	}
	if p := os.Getenv("GOTLA_TLA2TOOLS"); p != "" {
		if _, err := os.Stat(p); err != nil {
			return "", fmt.Errorf("tla2tools.jar not found at %s (from GOTLA_TLA2TOOLS): %v", p, err)
		}
		return p, nil
	}
	cache, err := cachedJar()
	if err == nil {
		if _, err := os.Stat(cache); err == nil {
			return cache, nil
		}
	}
	if os.Getenv("GOTLA_TLC_DOWNLOAD") != "1" {
		return "", fmt.Errorf("the TLC backend needs tla2tools.jar. Point GOTLA_TLA2TOOLS (or tla.TLCJar) at one, or set GOTLA_TLC_DOWNLOAD=1 to download TLA+ tools %s into %s", tlcVersion, cache)
	}
	if err != nil {
		return "", fmt.Errorf("cannot find a cache directory to download tla2tools.jar into: %v", err)
	}
	return cache, downloadJar(cache)
}

func downloadJar(dst string) error {
	resp, err := http.Get(tlcURL)
	if err != nil {
		return fmt.Errorf("downloading %s: %v", tlcURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %s: %s", tlcURL, resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), "tla2tools-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), resp.Body); err != nil {
		tmp.Close()
		return fmt.Errorf("downloading %s: %v", tlcURL, err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != tlcSHA256 {
		return fmt.Errorf("downloaded tla2tools.jar has SHA-256 %s, expected %s; not using it", got, tlcSHA256)
	}
	return os.Rename(tmp.Name(), dst)
}

var (
	reStates    = regexp.MustCompile(`(\d+) states generated, (\d+) distinct states found`)
	reInvariant = regexp.MustCompile(`Error: Invariant (\w+) is violated`)
	reLast      = regexp.MustCompile(`(?m)^/\\ last = <<"([^"]*)", (\d+), "([^"]*)", (\d+), "([^"]*)">>`)
)

// runTLC writes the spec, runs TLC on it and parses what it printed.
func (c *config) runTLC(spec *Spec) (*TLCRun, []choiceKey, error) {
	jar, err := c.findJar()
	if err != nil {
		return nil, nil, err
	}
	java := os.Getenv("GOTLA_JAVA")
	if java == "" {
		java = "java"
	}
	if _, err := exec.LookPath(java); err != nil {
		return nil, nil, fmt.Errorf("the TLC backend needs Java, but %q was not found on PATH (set GOTLA_JAVA to a java binary)", java)
	}
	jar, err = filepath.Abs(jar)
	if err != nil {
		return nil, nil, err
	}

	dir, keep := c.exportDir, true
	if dir == "" {
		dir = os.Getenv("GOTLA_TLA_DIR")
	}
	if dir == "" {
		keep = false
		if dir, err = os.MkdirTemp("", "gotlaplus-*"); err != nil {
			return nil, nil, err
		}
		defer os.RemoveAll(dir)
	} else if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, spec.Name+".tla"), []byte(spec.TLA), 0o644); err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, spec.Name+".cfg"), []byte(spec.CFG), 0o644); err != nil {
		return nil, nil, err
	}
	meta, err := os.MkdirTemp("", "gotlaplus-tlc-*")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(meta)

	ctx, cancel := context.WithTimeout(context.Background(), c.tlcTimeout)
	defer cancel()
	// One worker: TLC's breadth-first search then reports a shortest trace.
	// TLC unpacks its standard modules into java.io.tmpdir and removes them
	// when it exits, so two runs sharing a temp directory can delete each
	// other's files. Each run gets its own.
	cmd := exec.CommandContext(ctx, java, "-XX:+UseParallelGC", "-Djava.io.tmpdir="+meta, "-cp", jar, "tlc2.TLC",
		"-workers", "1", "-nowarning", "-metadir", meta, "-config", spec.Name+".cfg", spec.Name+".tla")
	cmd.Dir = dir
	raw, runErr := cmd.CombinedOutput()
	out := string(raw)
	if ctx.Err() != nil {
		return nil, nil, fmt.Errorf("TLC did not finish within %v", c.tlcTimeout)
	}

	run := &TLCRun{Output: out}
	if keep {
		run.Dir = dir
	}
	if m := reStates.FindAllStringSubmatch(out, -1); len(m) > 0 {
		last := m[len(m)-1]
		run.GeneratedStates, _ = strconv.Atoi(last[1])
		run.DistinctStates, _ = strconv.Atoi(last[2])
	}
	switch {
	case strings.Contains(out, "Error: Deadlock reached"):
		run.Violated = "Deadlock"
	case reInvariant.MatchString(out):
		run.Violated = reInvariant.FindStringSubmatch(out)[1]
	case strings.Contains(out, "Model checking completed. No error has been found."):
	default:
		return run, nil, fmt.Errorf("TLC did not produce a verdict (%v). Its output:\n%s", runErr, tail(out, 40))
	}

	var keys []choiceKey
	for _, m := range reLast.FindAllStringSubmatch(out, -1) {
		if m[1] == "" {
			continue // the initial state
		}
		i, _ := strconv.Atoi(m[2])
		j, _ := strconv.Atoi(m[4])
		k := choiceKey{p: m[1], alt: int32(i - 1), q: m[3], target: m[5]}
		if k.q != "" {
			k.qalt = int32(j - 1)
		}
		keys = append(keys, k)
	}
	run.TraceLength = len(keys)
	return run, keys, nil
}

func tail(s string, lines int) string {
	parts := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(parts) > lines {
		parts = parts[len(parts)-lines:]
	}
	return strings.Join(parts, "\n")
}

// replayKeys runs a schedule given by transition keys (TLC's counterexample)
// natively and returns the violation it ends in, with a Go trace.
func (c *config) replayKeys(model func(), keys []choiceKey) *Result {
	prefix := make([]pick, len(keys))
	for i := range keys {
		prefix[i] = pick{key: &keys[i]}
	}
	checkMu.Lock()
	defer checkMu.Unlock()
	return c.supervise(func(res *Result) {
		out := c.exec(model, prefix, nil, false)
		fail := out.fail
		if fail == nil && out.blocked != nil {
			fail = &failure{kind: Deadlock}
		}
		if fail != nil {
			res.Violation = c.violation(model, prefix, fail)
		}
	})
}

// viaTLC implements the tlc and both backends.
func (c *config) viaTLC(model func()) *Result {
	start := time.Now()
	spec, native := c.export(model)
	if native.Err != nil {
		return native
	}
	fail := func(format string, args ...any) *Result {
		return &Result{Err: fmt.Errorf(format, args...), Elapsed: time.Since(start), Backend: c.backendName()}
	}
	run, keys, err := c.runTLC(spec)
	if err != nil {
		r := fail("%v", err)
		r.TLC = run
		return r
	}
	if run.Violated == "Explored" {
		r := fail("the engines disagree: TLC reached a behaviour the native engine never explored (after %d steps). This is a bug in gotlaplus; please report it with the model", run.TraceLength)
		r.TLC = run
		return r
	}

	// Map TLC's counterexample back to Go by running its schedule natively.
	var mapped *Violation
	if run.Violated != "" {
		rep := c.replayKeys(model, keys)
		if rep.Err != nil {
			r := fail("TLC reported %s after %d steps, but its schedule cannot be run natively: %v", run.Violated, run.TraceLength, rep.Err)
			r.TLC = run
			return r
		}
		mapped = rep.Violation
		ok := mapped != nil
		if ok {
			switch run.Violated {
			case "Deadlock":
				ok = mapped.Kind == Deadlock
			case "Invariants":
				ok = mapped.Kind == InvariantViolated
			case "NoFailure":
				ok = mapped.Kind == AssertionFailed || mapped.Kind == Panic
			}
		}
		if !ok {
			r := fail("the engines disagree: TLC reported %s after %d steps, but running that schedule natively does not show it", run.Violated, run.TraceLength)
			r.TLC = run
			return r
		}
	}

	if c.backend == backendBoth {
		switch {
		case (native.Violation == nil) != (mapped == nil):
			r := fail("the engines disagree: native engine: %s; TLC: %s", verdict(native.Violation), verdict(mapped))
			r.TLC = run
			return r
		case mapped != nil && len(mapped.Trace) != len(native.Violation.Trace):
			r := fail("the engines disagree on the shortest counterexample: native engine %d steps, TLC %d steps", len(native.Violation.Trace)-1, len(mapped.Trace)-1)
			r.TLC = run
			return r
		case mapped == nil && native.States != run.DistinctStates:
			r := fail("the engines disagree on the number of distinct states: native engine %d, TLC %d", native.States, run.DistinctStates)
			r.TLC = run
			return r
		}
		native.Backend = c.backendName()
		native.TLC = run
		native.Elapsed = time.Since(start)
		return native
	}

	return &Result{
		Backend:     c.backendName(),
		States:      run.DistinctStates,
		Transitions: run.GeneratedStates,
		Depth:       native.Depth,
		Complete:    mapped == nil,
		Violation:   mapped,
		TLC:         run,
		Elapsed:     time.Since(start),
	}
}

func verdict(v *Violation) string {
	if v == nil {
		return "no violation"
	}
	return fmt.Sprintf("%s after %d steps", v.Headline(), len(v.Trace)-1)
}

func (c *config) backendName() string {
	switch c.backend {
	case backendTLC:
		return "tlc"
	case backendBoth:
		return "native+tlc"
	}
	return "native"
}
