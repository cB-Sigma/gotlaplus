// want: ok
package main

import (
	"slices"
	"sort"
	"strconv"
	"strings"
)

type user struct {
	name string
	age  int
}

func parse(line string) (user, error) {
	parts := strings.Split(strings.TrimSpace(line), ",")
	if len(parts) != 2 {
		return user{}, strconv.ErrSyntax
	}
	age, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return user{}, err
	}
	return user{name: strings.ToLower(parts[0]), age: age}, nil
}

func main() {
	u, err := parse("  Ada, 36 ")
	if err != nil || u.name != "ada" || u.age != 36 {
		panic("parse")
	}
	if _, err := parse("nobody"); err == nil {
		panic("a line without a comma")
	}
	if _, err := parse("x,old"); err != strconv.ErrSyntax {
		panic("a bad number")
	}
	s := "the quick brown fox"
	if !strings.Contains(s, "quick") || strings.Index(s, "brown") != 10 || !strings.HasPrefix(s, "the") ||
		!strings.HasSuffix(s, "fox") || strings.Count(s, "o") != 2 || len(strings.Fields(s)) != 4 {
		panic("searching")
	}
	if strings.Join([]string{"a", "b"}, "-") != "a-b" || strings.Repeat("ab", 2) != "abab" ||
		strings.ReplaceAll("a.b.c", ".", "") != "abc" || strings.ToUpper("go") != "GO" ||
		strings.TrimPrefix("v1.2", "v") != "1.2" || strings.Trim("--x--", "-") != "x" {
		panic("building")
	}
	var sb strings.Builder
	for i := 0; i < 3; i++ {
		sb.WriteString(strconv.Itoa(i))
	}
	if sb.String() != "012" || sb.Len() != 3 || strconv.FormatBool(true) != "true" {
		panic("builder")
	}
	nums := []int{3, 1, 2}
	sort.Ints(nums)
	names := []string{"cy", "al", "bo"}
	sort.Strings(names)
	if nums[0] != 1 || nums[2] != 3 || names[0] != "al" || !sort.IntsAreSorted(nums) || sort.SearchInts(nums, 2) != 1 {
		panic("sort")
	}
	users := []user{{"b", 30}, {"a", 20}, {"c", 25}}
	slices.SortFunc(users, func(x, y user) int { return x.age - y.age })
	slices.Reverse(nums)
	if users[0].name != "a" || users[2].name != "b" || nums[0] != 3 || !slices.Contains(names, "bo") ||
		slices.Index(names, "zz") != -1 || slices.Max(nums) != 3 || slices.Min([]float64{1.5, 0.5}) != 0.5 {
		panic("slices")
	}
	words := strings.Fields("b a")
	slices.Sort(words)
	if !slices.Equal(words, []string{"a", "b"}) {
		panic("slices.Sort on strings")
	}
}
