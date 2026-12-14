package doctor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// TestAnUnfinishedCheckIsNotDamage is the wording branch: quick_check on a large library can outlive its
// ceiling, and calling that "damaged" sends someone to their backups over a file nobody looked at. The two
// answers have to be different, and a real failure still has to be one.
func TestAnUnfinishedCheckIsNotDamage(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		want     Status
		wantWord string
		notWord  string
	}{
		{
			name:     "a timeout",
			err:      fmt.Errorf("quick_check: %w", context.DeadlineExceeded),
			want:     Warn,
			wantWord: "did not finish",
			notWord:  "damaged",
		},
		{
			name:     "a cancelled run",
			err:      fmt.Errorf("quick_check: %w", context.Canceled),
			want:     Warn,
			wantWord: "did not finish",
			notWord:  "damaged",
		},
		{
			name:     "a file that is actually wrong",
			err:      errors.New(`quick_check reported "*** in database main ***"`),
			want:     Fail,
			wantWord: "damaged",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := structuralCheckResult("/data/vesper.db", c.err)
			if got.Name != "database" {
				t.Errorf("check is named %q", got.Name)
			}
			if got.Status != c.want {
				t.Errorf("status = %s, want %s (%s)", got.Status, c.want, got.Detail)
			}
			if !strings.Contains(got.Detail, c.wantWord) {
				t.Errorf("detail %q does not say %q", got.Detail, c.wantWord)
			}
			if c.notWord != "" && strings.Contains(got.Detail, c.notWord) {
				t.Errorf("detail %q says %q, which is the other verdict", got.Detail, c.notWord)
			}
			if !strings.Contains(got.Detail, "/data/vesper.db") {
				t.Errorf("detail %q does not name the file", got.Detail)
			}
		})
	}
}
