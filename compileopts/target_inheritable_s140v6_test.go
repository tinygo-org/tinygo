package compileopts

import "testing"

// The nrf52840-s140v6-uf2 target has no triple of its own: it only exists so
// that board targets such as nrf52840-s140v6-uf2-generic can inherit from it.
// Building it directly fails with "No available targets are compatible with
// triple \"\"", so it must be hidden from the target listing while its
// children stay listed and buildable.
func TestNRF52840S140V6UF2InheritableOnly(t *testing.T) {
	specs, err := GetTargetSpecs()
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := specs["nrf52840-s140v6-uf2"]; ok {
		t.Error(`nrf52840-s140v6-uf2 cannot be built directly and must not appear in GetTargetSpecs`)
	}

	if _, ok := specs["nrf52840-s140v6-uf2-generic"]; !ok {
		t.Error(`nrf52840-s140v6-uf2-generic inherits from the parent and must remain in GetTargetSpecs`)
	}
}
