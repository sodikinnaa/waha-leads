package phone

import "testing"

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"0812-3456-7890":      "6281234567890",
		"812 3456 7890":       "6281234567890",
		"+62 812-3456-7890":   "6281234567890",
		"6281234567890":       "6281234567890",
		"+62 0812-3456-7890":  "6281234567890",
		"+62 (0)812-3456-789": "628123456789",
		"0062 812 3456 7890":  "6281234567890",
		// Kode negara lain tidak boleh berubah jadi nomor Indonesia.
		"+81 90-1234-5678": "819012345678",
		"0081 9012345678":  "819012345678",
		"+60 12-345 6789":  "60123456789",
		// Tanpa "+" dianggap nomor lokal.
		"819012345678": "62819012345678",
	} {
		if got, err := Normalize(in); err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; harus %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "abc", "0812", "+621234567890123456"} {
		if got, err := Normalize(in); err == nil {
			t.Errorf("Normalize(%q) harus ditolak, dapat %q", in, got)
		}
	}
}
