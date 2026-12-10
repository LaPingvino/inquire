package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/LaPingvino/inquire/slots"
)

// cmdSlots is inquire slots SAMPLE: where the sample's filler is, cut
// into slots with their roles and capacities (docs/TEMPLATES.md).
func cmdSlots(e *Env, c *ctx) error {
	if err := c.parse(1, 1); err != nil {
		return err
	}
	s, err := readSample(c.args[0])
	if err != nil {
		return err
	}
	return c.ok(e, s, slotsText(s))
}

// readSample reads a sample's slots.
func readSample(name string) (*slots.Sample, error) {
	format := slots.FormatOf(name)
	if format == "" {
		return nil, usage("a sample is a .docx, .dotx, .odt, .ott, .pptx or .potx")
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return slots.Find(data, format)
}

// slotsText is the slots as lines: id, container, role, filler, what it
// holds, its text.
func slotsText(s *slots.Sample) string {
	var b strings.Builder
	for _, sl := range s.Slots {
		fmt.Fprintf(&b, "%-12s %-8s %-10s %-11s %-28s %q", sl.ID, sl.Container, sl.Role, sl.Filler, holds(sl), firstWords(sl.Text))
		if sl.Tag != "" {
			fmt.Fprintf(&b, " tag=%q", sl.Tag)
		}
		if len(sl.Blocks) > 1 {
			fmt.Fprintf(&b, " (%s)", strings.Join(sl.Blocks, " "))
		}
		b.WriteString("\n")
	}
	if len(s.Slots) == 0 {
		b.WriteString("no filler found\n")
	}
	for _, f := range s.Fields {
		if f.Text != "" {
			fmt.Fprintf(&b, "field {{%s}} (%s %s in %s)\n", f.Name, f.Kind, f.Text, f.Part)
			continue
		}
		fmt.Fprintf(&b, "field {{%s}} (%s in %s)\n", f.Name, f.Kind, f.Part)
	}
	for _, n := range s.Notes {
		fmt.Fprintf(&b, "note: %s\n", n)
	}
	return b.String()
}

// holds says a slot's capacity in words.
func holds(sl slots.Slot) string {
	c := sl.Capacity
	switch {
	case sl.Container == slots.PictureBox:
		return fmt.Sprintf("picture %g×%gpt", c.W, c.H)
	case c.Elastic:
		return fmt.Sprintf("grows, ~%d words a line", c.PerLine)
	case c.Lines > 0:
		return fmt.Sprintf("~%d words in %d %s", c.Words, c.Lines, plural("line", c.Lines))
	}
	return ""
}

func firstWords(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40]) + "…"
	}
	return s
}
