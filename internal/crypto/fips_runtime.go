package crypto

import "crypto/fips140"

func fipsEnabled() bool { return fips140.Enabled() }

func fipsVersion() string { return fips140.Version() }
