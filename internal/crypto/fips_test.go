package crypto

import "testing"

func TestModuleAtLeast(t *testing.T) {
	if !ModuleAtLeast("v1.26.0", minModule) {
		t.Fatal("v1.26.0 must satisfy minModule")
	}
	if !ModuleAtLeast("v1.27.0", minModule) {
		t.Fatal("v1.27.0 must satisfy minModule")
	}
	if !ModuleAtLeast("v2.0.0", minModule) {
		t.Fatal("v2.0.0 must satisfy minModule")
	}
	if ModuleAtLeast("v1.0.0", minModule) {
		t.Fatal("v1.0.0 must not satisfy minModule")
	}
	if ModuleAtLeast("v1.25.9", minModule) {
		t.Fatal("v1.25.9 must not satisfy minModule")
	}
	for _, v := range []string{"", "certified", "v1.0.0", "1.26.0", "v1", "bogus"} {
		if v != "v1.0.0" && ModuleAtLeast(v, minModule) {
			t.Fatalf("%q must fail closed", v)
		}
	}
	if ModuleAtLeast("certified", minModule) {
		t.Fatal("certified alias must fail closed")
	}
}

func TestRequireFIPSUsesMinModule(t *testing.T) {
	st := Current()
	if !st.Enabled {
		t.Skip("FIPS mode is off in this test binary")
	}
	if err := RequireFIPS(); err != nil {
		t.Fatal(err)
	}
	if !ModuleAtLeast(st.Version, minModule) {
		t.Fatalf("linked module %s is below %s", st.Version, minModule)
	}
	if st.Version == "v1.0.0" || st.Version == "certified" {
		t.Fatalf("linked module %s has no ML-DSA", st.Version)
	}
}
