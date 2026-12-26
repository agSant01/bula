package crypto

import (
	"fmt"
	"strconv"
	"strings"
)

const minModule = "v1.26.0"

// Status is the FIPS 140-3 runtime report.
type Status struct {
	Enabled bool
	Version string
}

// Current returns the linked FIPS module status.
func Current() Status {
	return Status{
		Enabled: fipsEnabled(),
		Version: fipsVersion(),
	}
}

// RequireFIPS refuses to continue unless FIPS 140-3 mode is on
// and the linked module is at least v1.26.0, which includes ML-DSA.
func RequireFIPS() error {
	st := Current()
	if !st.Enabled {
		return fmt.Errorf("FIPS 140-3 mode is off; rebuild with GOFIPS140=%s", minModule)
	}
	if !ModuleAtLeast(st.Version, minModule) {
		return fmt.Errorf("FIPS module %s is below %s (needs ML-DSA); rebuild with GOFIPS140=%s", st.Version, minModule, minModule)
	}
	return nil
}

// ModuleAtLeast reports whether got is a vMAJOR.MINOR.PATCH string
// at least min, such as v1.26.0. Unknown strings fail closed.
func ModuleAtLeast(got, min string) bool {
	gv, ok := parseModule(got)
	if !ok {
		return false
	}
	mv, ok := parseModule(min)
	if !ok {
		return false
	}
	for i := range gv {
		if gv[i] != mv[i] {
			return gv[i] > mv[i]
		}
	}
	return true
}

func parseModule(v string) ([3]int, bool) {
	v = strings.TrimSpace(v)
	v, ok := strings.CutPrefix(v, "v")
	if !ok || v == "" {
		return [3]int{}, false
	}
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return [3]int{}, false
	}
	var out [3]int
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}
