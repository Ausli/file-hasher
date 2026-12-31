package format

import "testing"

func TestFileSize(t *testing.T) {
	cases := map[int64]string{
		0:             "0 B",
		1023:          "1023 B",
		1024:          "1.00 KB",
		1536:          "1.50 KB",
		1 << 20:       "1.00 MB",
		1<<30 + 1<<29: "1.50 GB",
		1 << 60:       "1.00 EB",
	}
	for in, want := range cases {
		if got := FileSize(in); got != want {
			t.Errorf("FileSize(%d) = %q, want %q", in, got, want)
		}
	}
}
