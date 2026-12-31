package todos

import (
	"reflect"
	"testing"
)

func TestParseAndSerializeRoundTrip(t *testing.T) {
	lines := []string{
		"(A) 2026-01-05 Fix the kitchen sink +home @errands due:2026-01-12",
		"x 2026-01-07 2026-01-05 Order replacement cartridge +home",
		"2026-01-06 Read up on P-traps +home +reading @computer",
		"Plain task",
		"(Z)  due:2026-02-01  weird   spacing\t+proj\t@ctx  trailing  ",
		"task with unicode — 日本語 +café @errands rec:1w t:2026-01-05 unknown:value",
		"x 2026-01-07 done with no creation date due:2026-01-08",
		"x done without a completion date",
		"\tindented task with tab\t+project\t",
		"(A) 2026-01-05",
		"See https://example.com/path and mail me",
		"emoji 🧹 +chores @home  ",
	}
	for _, raw := range lines {
		t.Run(raw, func(t *testing.T) {
			got, err := Apply(raw, Change{}, "2026-12-23")
			if err != nil {
				t.Fatalf("Apply(empty) error = %v", err)
			}
			if got != raw {
				t.Errorf("empty change altered line:\n got %q\nwant %q", got, raw)
			}
			if Hash(raw) == "" || len(Hash(raw)) != 64 {
				t.Errorf("Hash(%q) = %q, want 64 hex chars", raw, Hash(raw))
			}
		})
	}
}

func TestParseFields(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want Todo
	}{
		{
			name: "open with priority and creation date",
			raw:  "(A) 2026-01-05 Fix the kitchen sink +home @errands due:2026-01-12 rec:1w",
			want: Todo{
				Raw:            "(A) 2026-01-05 Fix the kitchen sink +home @errands due:2026-01-12 rec:1w",
				Priority:       "A",
				CreationDate:   "2026-01-05",
				Description:    "Fix the kitchen sink +home @errands due:2026-01-12 rec:1w",
				Projects:       []string{"home"},
				Contexts:       []string{"errands"},
				Due:            "2026-01-12",
				Metadata:       map[string]string{"due": "2026-01-12", "rec": "1w"},
				Completed:      false,
				CompletionDate: "",
			},
		},
		{
			name: "completed with dates",
			raw:  "x 2026-01-07 2026-01-05 Order replacement cartridge +home",
			want: Todo{
				Raw:            "x 2026-01-07 2026-01-05 Order replacement cartridge +home",
				Completed:      true,
				CompletionDate: "2026-01-07",
				CreationDate:   "2026-01-05",
				Description:    "Order replacement cartridge +home",
				Projects:       []string{"home"},
				Contexts:       []string{},
				Metadata:       map[string]string{},
			},
		},
		{
			name: "plain task",
			raw:  "Read up on P-traps +home +reading @computer",
			want: Todo{
				Raw:         "Read up on P-traps +home +reading @computer",
				Description: "Read up on P-traps +home +reading @computer",
				Projects:    []string{"home", "reading"},
				Contexts:    []string{"computer"},
				Metadata:    map[string]string{},
			},
		},
		{
			name: "url is not metadata",
			raw:  "See https://example.com/path",
			want: Todo{
				Raw:         "See https://example.com/path",
				Description: "See https://example.com/path",
				Projects:    []string{},
				Contexts:    []string{},
				Metadata:    map[string]string{},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Parse(tc.raw)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Parse(%q)\n got %+v\nwant %+v", tc.raw, got, tc.want)
			}
		})
	}
}

func boolPtr(v bool) *bool { return &v }

func strPtr(v string) *string { return &v }

func TestApplyMutationsPreserveUntouchedBytes(t *testing.T) {
	today := "2026-12-23"

	cases := []struct {
		name   string
		raw    string
		change Change
		want   string
	}{
		{
			name:   "complete removes priority and prepends date",
			raw:    "(A) 2026-01-05 Fix the kitchen sink +home @errands due:2026-01-12",
			change: Change{Completed: boolPtr(true)},
			want:   "x 2026-12-23 2026-01-05 Fix the kitchen sink +home @errands due:2026-01-12",
		},
		{
			name:   "uncomplete removes marker and completion date only",
			raw:    "x 2026-01-07 2026-01-05 Order replacement cartridge +home",
			change: Change{Completed: boolPtr(false)},
			want:   "2026-01-05 Order replacement cartridge +home",
		},
		{
			name:   "uncomplete without completion date",
			raw:    "x done without a completion date",
			change: Change{Completed: boolPtr(false)},
			want:   "done without a completion date",
		},
		{
			name:   "change priority in place",
			raw:    "(A) 2026-01-05 Fix +home",
			change: Change{Priority: strPtr("B")},
			want:   "(B) 2026-01-05 Fix +home",
		},
		{
			name:   "add priority",
			raw:    "Fix +home",
			change: Change{Priority: strPtr("C")},
			want:   "(C) Fix +home",
		},
		{
			name:   "remove priority",
			raw:    "(A) 2026-01-05 Fix +home",
			change: Change{Priority: strPtr("")},
			want:   "2026-01-05 Fix +home",
		},
		{
			name:   "replace due in place preserves spacing",
			raw:    "Task  due:2026-01-12   +home  ",
			change: Change{Due: strPtr("2026-02-01")},
			want:   "Task  due:2026-02-01   +home  ",
		},
		{
			name:   "add due preserves trailing whitespace",
			raw:    "Task\t+home  ",
			change: Change{Due: strPtr("2026-02-01")},
			want:   "Task\t+home due:2026-02-01  ",
		},
		{
			name:   "remove due",
			raw:    "Task due:2026-01-12 +home",
			change: Change{Due: strPtr("")},
			want:   "Task +home",
		},
		{
			name:   "edit description keeps trailing whitespace",
			raw:    "(A) 2026-01-05 Old text +home  ",
			change: Change{Description: strPtr("New text")},
			want:   "(A) 2026-01-05 New text  ",
		},
		{
			name:   "change description and due together",
			raw:    "(A) 2026-01-05 Old text +home @errands due:2026-01-12",
			change: Change{Description: strPtr("New text +home @errands due:2026-01-12"), Due: strPtr("2026-02-01")},
			want:   "(A) 2026-01-05 New text +home @errands due:2026-02-01",
		},
		{
			name:   "set note metadata inline preserves spacing",
			raw:    "Task  due:2026-01-12 note:old  +home  ",
			change: Change{Note: strPtr("01ARZ3NDEKTSV4RRFFQ69G5FAV")},
			want:   "Task  due:2026-01-12 note:01ARZ3NDEKTSV4RRFFQ69G5FAV  +home  ",
		},
		{
			name:   "add note metadata before trailing whitespace",
			raw:    "Task\t+home  ",
			change: Change{Note: strPtr("notes/kitchen.md")},
			want:   "Task\t+home note:notes/kitchen.md  ",
		},
		{
			name:   "clear note metadata",
			raw:    "Task +home note:notes/kitchen.md @desk",
			change: Change{Note: strPtr("")},
			want:   "Task +home @desk",
		},
		{
			name:   "change description and note together",
			raw:    "Old text note:old +home",
			change: Change{Description: strPtr("New text note:old +home"), Note: strPtr("notes/new.md")},
			want:   "New text note:notes/new.md +home",
		},
		{
			name:   "add project and context",
			raw:    "Task +home",
			change: Change{AddProjects: []string{"+work"}, AddContexts: []string{"computer"}},
			want:   "Task +home +work @computer",
		},
		{
			name:   "add existing project is a no-op",
			raw:    "Task +home",
			change: Change{AddProjects: []string{"home"}},
			want:   "Task +home",
		},
		{
			name:   "remove project keeps context",
			raw:    "Task +home +work @computer",
			change: Change{RmProjects: []string{"home"}},
			want:   "Task +work @computer",
		},
		{
			name:   "remove context preserves trailing whitespace",
			raw:    "Task @computer  ",
			change: Change{RmContexts: []string{"computer"}},
			want:   "Task  ",
		},
		{
			name:   "combined change",
			raw:    "(A) Task due:2026-01-12 +home @errands",
			change: Change{Completed: boolPtr(true), Due: strPtr("2026-03-04"), RmContexts: []string{"errands"}, AddProjects: []string{"garden"}},
			want:   "x 2026-12-23 Task due:2026-03-04 +home +garden",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Apply(tc.raw, tc.change, today)
			if err != nil {
				t.Fatalf("Apply() error = %v", err)
			}
			if got != tc.want {
				t.Errorf("Apply()\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestApplyValidation(t *testing.T) {
	cases := []struct {
		name   string
		raw    string
		change Change
		today  string
	}{
		{"bad priority", "Task", Change{Priority: strPtr("AA")}, "2026-12-23"},
		{"lowercase priority", "Task", Change{Priority: strPtr("a")}, "2026-12-23"},
		{"priority on completed", "x 2026-01-01 Task", Change{Priority: strPtr("A")}, "2026-12-23"},
		{"bad due", "Task", Change{Due: strPtr("tomorrow")}, "2026-12-23"},
		{"bad today", "(A) Task", Change{Completed: boolPtr(true)}, "today"},
		{"bad project token", "Task", Change{AddProjects: []string{"two words"}}, "2026-12-23"},
		{"bad note ref", "Task", Change{Note: strPtr("two words")}, "2026-12-23"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := Apply(tc.raw, tc.change, tc.today); err == nil {
				t.Errorf("Apply() = %q, want error", got)
			}
		})
	}
}
