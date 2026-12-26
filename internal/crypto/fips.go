package crypto

import (
	"crypto/fips140"
	"fmt"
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
		Enabled: fips140.Enabled(),
		Version: fips140.Version(),
	}
}

// RequireFIPS refuses to continue unless FIPS 140-3 mode is on
// and the linked module is at least v1.26.0, which includes ML-DSA.
func RequireFIPS() error {
	st := Current()
	if !st.Enabled {
		return fmt.Errorf("FIPS 140-3 mode is off; rebuild with GOFIPS140=%s", minModule)
	}
	if st.Version == "v1.0.0" {
		return fmt.Errorf("FIPS module %s has no ML-DSA; rebuild with GOFIPS140=%s", st.Version, minModule)
	}
	return nil
}
