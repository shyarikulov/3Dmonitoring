package brand

import "testing"

func TestValidate(t *testing.T) {
	ok := map[string]string{
		"  Zavod   NOC ": "Zavod NOC",
		"Шерзод IT":      "Шерзод IT",
		"O'zbekiston-3D": "O'zbekiston-3D",
		"line\nbreak":    "line break", // whitespace is normalised, not rejected
		"":               "",
		"   ":            "",
	}
	for in, want := range ok {
		got, err := Validate(in)
		if err != nil || got != want {
			t.Fatalf("%q -> %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{`<script>`, `a"b`, "x:y", "-lead", "a\x00b", "12345678901234567890123456789012345678901"} {
		if _, err := Validate(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}
