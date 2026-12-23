// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"encoding/csv"
	"os"
	"slices"
	"testing"
)

// Every API resource has a kind, or a row in docs/coverage/priority.csv that
// says why not; and no row outlives the kind that answers it.
func TestEveryResourceHasAKindOrAReason(t *testing.T) {
	reasons := map[string]bool{}
	for _, row := range readCSV(t, "docs/coverage/priority.csv", "resource", "category", "rationale") {
		if reasons[row[0]] {
			t.Errorf("%s: two rows in priority.csv", row[0])
		}
		if row[1] == "" || row[2] == "" {
			t.Errorf("%s: a row in priority.csv needs a category and a rationale", row[0])
		}
		reasons[row[0]] = true
	}
	for _, row := range readCSV(t, "docs/coverage/resources.csv", "resource", "official_terraform", "ours_kinds") {
		covered := row[1] != "" || row[2] != ""
		switch {
		case !covered && !reasons[row[0]]:
			t.Errorf("%s has no kind: add one, or a row in docs/coverage/priority.csv saying why not", row[0])
		case covered && reasons[row[0]]:
			t.Errorf("%s has a kind: remove its row from docs/coverage/priority.csv", row[0])
		}
		delete(reasons, row[0])
	}
	for resource := range reasons {
		t.Errorf("%s: in priority.csv, but not a resource of the API", resource)
	}
}

// readCSV returns the named columns of each row.
func readCSV(t *testing.T, file string, columns ...string) [][]string {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	var out [][]string
	for _, row := range rows[1:] {
		var picked []string
		for _, c := range columns {
			i := slices.Index(rows[0], c)
			if i < 0 {
				t.Fatalf("%s has no column %s", file, c)
			}
			picked = append(picked, row[i])
		}
		out = append(out, picked)
	}
	return out
}
