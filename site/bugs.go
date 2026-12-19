package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// A bug is one model under examples/realbugs: where the bug was reported,
// what kind it is, and what the checker found when run on the model.
type bug struct {
	Package  string `json:"package"`
	Project  string `json:"project"`
	Upstream string `json:"upstream"`
	Kind     string `json:"kind"`
	Summary  string `json:"summary"`
	Found    string `json:"found"`  // the checker's headline
	Steps    int    `json:"steps"`  // length of the shortest counterexample
	States   int    `json:"states"` // states explored before it was found
}

var (
	reSchedule = regexp.MustCompile(`shortest schedule: (\d+) steps? \((\d+) states? explored`)
	reHeadline = regexp.MustCompile(`tla: (.*)$`)
)

// collectBugs runs every model's tests and writes bugs.json. It fails if any
// test fails, so the published list only ever contains bugs the checker
// actually finds and fixes it actually passes.
func collectBugs(root, out string) {
	dirs, _ := filepath.Glob(filepath.Join(root, "*"))
	meta := map[string]*bug{}
	for _, d := range dirs {
		name := filepath.Base(d)
		src, err := os.ReadFile(filepath.Join(d, name+".go"))
		if err != nil {
			continue // not a model (internal helpers)
		}
		b := &bug{Package: name}
		for p := range projectNames {
			if strings.HasPrefix(name, p) {
				b.Project = p
			}
		}
		if b.Project == "" {
			log.Fatalf("%s: unknown project prefix", name)
		}
		inSummary := false
		for _, line := range strings.Split(string(src), "\n") {
			if !strings.HasPrefix(line, "//") {
				break
			}
			text := strings.TrimSpace(strings.TrimPrefix(line, "//"))
			switch {
			case strings.HasPrefix(text, "Package "+name):
				b.Summary = strings.TrimSpace(strings.TrimPrefix(text, "Package "+name))
				inSummary = true
			case strings.HasPrefix(text, "Upstream:"):
				b.Upstream = strings.TrimSpace(strings.TrimPrefix(text, "Upstream:"))
			case strings.HasPrefix(text, "Kind:"):
				b.Kind = strings.TrimSpace(strings.TrimPrefix(text, "Kind:"))
			case text == "":
				inSummary = false
			case inSummary:
				b.Summary += " " + text // the first sentence can wrap
			}
		}
		b.Summary = strings.TrimSuffix(b.Summary, ".")
		if b.Upstream == "" || b.Kind == "" || b.Summary == "" {
			log.Fatalf("%s: doc comment needs a summary line, Upstream: and Kind:", name)
		}
		meta[name] = b
	}

	cmd := exec.Command("go", "test", "./examples/realbugs/...", "-count=1", "-v")
	cmd.Dir = filepath.Join(root, "..", "..")
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, os.Stderr
	if err := cmd.Run(); err != nil {
		os.Stderr.Write(buf.Bytes())
		log.Fatalf("real-bug models do not all pass: %v", err)
	}
	var headline string
	steps, states := -1, -1
	seen := map[string]bool{}
	sc := bufio.NewScanner(&buf)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if m := reSchedule.FindStringSubmatch(line); m != nil && steps < 0 {
			steps, _ = strconv.Atoi(m[1])
			states, _ = strconv.Atoi(m[2])
		} else if m := reHeadline.FindStringSubmatch(line); m != nil && headline == "" && !strings.Contains(line, "shortest schedule") {
			headline = m[1]
		}
		if strings.HasPrefix(line, "ok  \t") {
			name := filepath.Base(strings.Fields(line)[1])
			if b := meta[name]; b != nil {
				if steps < 0 || headline == "" {
					log.Fatalf("%s: the test did not log the violation (use t.Logf with Violation.Format)", name)
				}
				b.Found, b.Steps, b.States = headline, steps, states
				seen[name] = true
			}
			headline, steps, states = "", -1, -1
		}
	}
	var list []*bug
	for name, b := range meta {
		if !seen[name] {
			log.Fatalf("%s: no test result", name)
		}
		list = append(list, b)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Package < list[j].Package })
	data, _ := json.MarshalIndent(list, "", "  ")
	if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%d real-bug models recorded in %s\n", len(list), out)
}

var projectNames = map[string]string{
	"kubernetes": "Kubernetes", "moby": "Docker", "etcd": "etcd", "grpc": "gRPC-Go",
	"cockroach": "CockroachDB", "istio": "Istio", "serving": "Knative Serving",
	"hugo": "Hugo", "syncthing": "Syncthing", "boltdb": "BoltDB",
}

// expandBugs fills the placeholders a page can use to show the recorded
// real-bug results: <!--bugs:count-->, <!--bugs:projects--> and
// <!--bugs:table-->.
func expandBugs(body string) string {
	if !strings.Contains(body, "<!--bugs:") {
		return body
	}
	data, err := os.ReadFile("bugs.json")
	if err != nil {
		log.Fatalf("bugs.json: %v (run: go run . bugs)", err)
	}
	var list []bug
	if err := json.Unmarshal(data, &list); err != nil {
		log.Fatal(err)
	}
	per := map[string][]bug{}
	for _, b := range list {
		per[b.Project] = append(per[b.Project], b)
	}
	var projects []string
	for p := range per {
		if projectNames[p] == "" {
			log.Fatalf("unknown project %q", p)
		}
		projects = append(projects, p)
	}
	sort.Slice(projects, func(i, j int) bool {
		if len(per[projects[i]]) != len(per[projects[j]]) {
			return len(per[projects[i]]) > len(per[projects[j]])
		}
		return projects[i] < projects[j]
	})
	var summary, table strings.Builder
	summary.WriteString("| Project | Bugs modelled |\n| --- | --- |\n")
	for _, p := range projects {
		fmt.Fprintf(&summary, "| [%s](#%s) | %d |\n", projectNames[p], p, len(per[p]))
	}
	for _, p := range projects {
		fmt.Fprintf(&table, "\n## %s {#%s}\n\n| Bug | What went wrong | Checker reports | Steps |\n| --- | --- | --- | --- |\n", projectNames[p], p)
		for _, b := range per[p] {
			label := strings.TrimPrefix(b.Package, p)
			if strings.HasPrefix(label, "c") {
				label = label[1:]
			} else {
				label = "#" + label
			}
			found := b.Found
			if i := strings.Index(found, ":"); i > 0 {
				found = found[:i]
			}
			if strings.HasPrefix(found, "invariant") {
				found = strings.Replace(strings.Replace(found, "invariant \"no data race on", "data race on", 1), "\" violated", "", 1)
			}
			found = strings.TrimSuffix(found, " in model")
			sum := strings.TrimPrefix(b.Summary, "models ")
			fmt.Fprintf(&table, "| [%s](%s) | %s ([model](https://github.com/cB-Sigma/gotlaplus/tree/main/examples/realbugs/%s)) | %s | %d |\n",
				label, b.Upstream, sum, b.Package, found, b.Steps)
		}
	}
	body = strings.ReplaceAll(body, "<!--bugs:count-->", strconv.Itoa(len(list)))
	body = strings.ReplaceAll(body, "<!--bugs:projects-->", summary.String())
	body = strings.ReplaceAll(body, "<!--bugs:table-->", table.String())
	return body
}
