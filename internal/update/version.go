package update

import (
	"regexp"
	"strconv"
	"strings"
)

// semver is a parsed vN.N[.N...][-PRE] version. The project tags releases
// with four numeric parts (v1.0.2.0725: semver + release date), so any number
// of numeric parts is accepted; missing parts compare as 0.
type semver struct {
	nums []int
	pre  []string
}

var gitDescribeSuffix = regexp.MustCompile(`-\d+-g[0-9a-f]+(-dirty)?$`)

// IsReleaseVersion reports whether v is a tagged release build that can be
// compared against GitHub releases. "dev", bare commit hashes and
// `git describe` builds past a tag (v1.2.3-4-gabc123[-dirty]) are not.
func IsReleaseVersion(v string) bool {
	if strings.HasSuffix(v, "-dirty") || gitDescribeSuffix.MatchString(v) {
		return false
	}
	_, ok := parseSemver(v)
	return ok
}

func parseSemver(v string) (semver, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return semver{}, false
	}
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i] // build metadata does not affect precedence
	}
	core, pre, _ := strings.Cut(v, "-")
	parts := strings.Split(core, ".")
	if len(parts) > 6 {
		return semver{}, false
	}
	var s semver
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return semver{}, false
		}
		s.nums = append(s.nums, n)
	}
	if pre != "" {
		s.pre = strings.Split(pre, ".")
	}
	return s, true
}

// compareVersions returns -1, 0 or 1 comparing a to b by semver precedence.
// ok is false when either side does not parse.
func compareVersions(a, b string) (cmp int, ok bool) {
	va, okA := parseSemver(a)
	vb, okB := parseSemver(b)
	if !okA || !okB {
		return 0, false
	}
	for i := 0; i < len(va.nums) || i < len(vb.nums); i++ {
		if x, y := at(va.nums, i), at(vb.nums, i); x != y {
			return sign(x - y), true
		}
	}
	// A release outranks any pre-release of the same core version.
	switch {
	case len(va.pre) == 0 && len(vb.pre) == 0:
		return 0, true
	case len(va.pre) == 0:
		return 1, true
	case len(vb.pre) == 0:
		return -1, true
	}
	for i := 0; i < len(va.pre) && i < len(vb.pre); i++ {
		if c := comparePre(va.pre[i], vb.pre[i]); c != 0 {
			return c, true
		}
	}
	return sign(len(va.pre) - len(vb.pre)), true
}

func at(nums []int, i int) int {
	if i < len(nums) {
		return nums[i]
	}
	return 0
}

func comparePre(a, b string) int {
	na, errA := strconv.Atoi(a)
	nb, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil:
		return sign(na - nb)
	case errA == nil:
		return -1 // numeric identifiers sort before alphanumeric ones
	case errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
