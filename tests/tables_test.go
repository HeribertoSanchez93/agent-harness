package conformance

import (
	"strings"
	"testing"
)

func TestValidateEnforcesTableSchema(t *testing.T) {
	raw := "{}"
	tests := []struct {
		name    string
		table   string
		c       hookCase
		wantErr string
	}{
		{
			name:  "case table accepts allow",
			table: tableCases,
			c:     hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictAllow},
		},
		{
			name:  "case table accepts deny",
			table: tableCases,
			c:     hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictDeny},
		},
		{
			name:    "case table rejects a leak description",
			table:   tableCases,
			c:       hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictDeny, Leak: "still open"},
			wantErr: "leak is only valid in " + tableLeaks,
		},
		{
			name:  "case table accepts a denial the scripts still allow",
			table: tableCases,
			c:     hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictDeny, Legacy: verdictAllow},
		},
		{
			name:    "case table rejects a legacy denial",
			table:   tableCases,
			c:       hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictAllow, Legacy: verdictDeny},
			wantErr: "legacy can only be",
		},
		{
			name:    "case table rejects a legacy equal to the verdict",
			table:   tableCases,
			c:       hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictAllow, Legacy: verdictAllow},
			wantErr: "legacy can only be",
		},
		{
			name:    "leak table rejects legacy",
			table:   tableLeaks,
			c:       hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictDeny, Leak: "still open", Legacy: verdictAllow},
			wantErr: "legacy is only valid in " + tableCases,
		},
		{
			name:  "leak table accepts deny with a description",
			table: tableLeaks,
			c:     hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictDeny, Leak: "still open"},
		},
		{
			name:    "leak table rejects allow",
			table:   tableLeaks,
			c:       hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictAllow, Leak: "still open"},
			wantErr: `known leaks must expect "deny"`,
		},
		{
			name:    "leak table rejects a missing description",
			table:   tableLeaks,
			c:       hookCase{ID: "a", Check: "block-npm", Raw: &raw, Expect: verdictDeny},
			wantErr: "missing leak description",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validate(tt.c, tt.table, map[string]bool{})
			switch {
			case tt.wantErr == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tt.wantErr != "" && err == nil:
				t.Fatalf("got no error, want one containing %q", tt.wantErr)
			case tt.wantErr != "" && !strings.Contains(err.Error(), tt.wantErr):
				t.Fatalf("got error %q, want one containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestDecodeCaseRejectsTrailingContent(t *testing.T) {
	line := `{"id":"a","check":"block-npm","raw":"{}","expect":"deny"}`

	if _, err := decodeCase(line); err != nil {
		t.Fatalf("valid line rejected: %v", err)
	}
	for _, trailing := range []string{` {"id":"b"}`, ` x`, ` 1`} {
		if _, err := decodeCase(line + trailing); err == nil {
			t.Errorf("line with trailing content %q was accepted", trailing)
		}
	}
}

func TestSharedIDs(t *testing.T) {
	cases := []hookCase{{ID: "one"}, {ID: "two"}, {ID: "three"}}
	leaks := []hookCase{{ID: "four"}, {ID: "two"}}

	got := sharedIDs(cases, leaks)
	if len(got) != 1 || got[0] != "two" {
		t.Fatalf("got %v, want [two]", got)
	}
	if got := sharedIDs(cases, []hookCase{{ID: "five"}}); len(got) != 0 {
		t.Fatalf("got %v, want no shared ids", got)
	}
}

// An id names one action. The same id in both tables would give that action
// two contradictory expectations.
func TestTablesShareNoIDs(t *testing.T) {
	shared := sharedIDs(loadCases(t, tableCases), loadCases(t, tableLeaks))
	if len(shared) != 0 {
		t.Fatalf("ids present in both %s and %s: %v", tableCases, tableLeaks, shared)
	}
}
