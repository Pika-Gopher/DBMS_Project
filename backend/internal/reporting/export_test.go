package reporting

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
)

func TestCSVProtectsSpreadsheetFormulas(t *testing.T) {
	data, err := CSV([][]string{{"name", "value"}, {"Alice", "=2+3"}, {"Bob", "  @cmd"}, {"Carol", "plain"}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if rows[1][1] != "'=2+3" || rows[2][1] != "'  @cmd" || rows[3][1] != "plain" {
		t.Fatalf("unexpected CSV: %v", rows)
	}
}

func TestPDFEscapesContentAndPaginates(t *testing.T) {
	rows := make([][]string, 55)
	for i := range rows {
		rows[i] = []string{"A (name) \\ value"}
	}
	data := PDF("Report", rows)
	if !bytes.HasPrefix(data, []byte("%PDF-1.4")) || !bytes.HasSuffix(data, []byte("%%EOF\n")) {
		t.Fatal("invalid PDF framing")
	}
	if !strings.Contains(string(data), "/Count 2") || !strings.Contains(string(data), `A \(name\) \\ value`) {
		t.Fatal("PDF is not paginated or escaped")
	}
}
