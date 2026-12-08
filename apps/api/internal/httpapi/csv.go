package httpapi

import (
	"bytes"
	"encoding/csv"
	"strings"
)

// csvBytes writes rows with a BOM so Excel opens UTF-8, and neutralises cells that would run as formulas.
func csvBytes(rows [][]string) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	for _, r := range rows {
		out := make([]string, len(r))
		for i, cell := range r {
			if cell != "" && strings.ContainsAny(cell[:1], "=+-@\t\r") {
				cell = "'" + cell
			}
			out[i] = cell
		}
		_ = w.Write(out)
	}
	w.Flush()
	return buf.Bytes()
}
