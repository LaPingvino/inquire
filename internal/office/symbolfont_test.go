package office

import "testing"

func TestBulletChar(t *testing.T) {
	for _, c := range []struct {
		font, in, want string
		plain          bool
	}{
		{"Symbol", "", "•", true},
		{"Wingdings", "", "➢", true},
		{"Wingdings", "", "✔", true},
		{"Wingdings", "", "", false}, // not in the table: kept in its font
		{"Arial", "–", "–", true},
		{"Courier New", "o", "o", true},
	} {
		got, plain := BulletChar(c.font, c.in)
		if got != c.want || plain != c.plain {
			t.Errorf("%s %q: %q %v, want %q %v", c.font, c.in, got, plain, c.want, c.plain)
		}
	}
}
