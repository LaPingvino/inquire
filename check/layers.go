package check

import (
	"path"
	"reflect"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inquire/bundle"
)

// layerTraps are a bundle's layers that are not read as their writer
// meant: a .toml file at the top of a folder or .inq that is no layer
// (meta.toml: its tables go into data.toml or the front matter), and
// [meta] keys that are no metadata (they are dropped on read).
func layerTraps(b *bundle.Bundle) []Problem {
	var ps []Problem
	if b.Form != bundle.Single {
		var names []string
		for name := range b.Files {
			if !strings.Contains(name, "/") && strings.EqualFold(path.Ext(name), ".toml") {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		for _, name := range names {
			ps = append(ps, Problem{Warning, "unknown_layer", name, "not a layer of a bundle (" + strings.Join(
				[]string{bundle.StylesFile, bundle.LayoutFile, bundle.DataFile}, ", ") +
				"): it is not read; [meta] and the fields go into " + bundle.DataFile})
		}
	}
	where, text := bundle.DataFile, b.DataTOML
	if b.Front != "" && !b.FrontYAML {
		where, text = "front matter", b.Front
	}
	var data map[string]any
	if _, err := toml.Decode(text, &data); err != nil {
		return ps
	}
	meta, _ := data["meta"].(map[string]any)
	known := metaKeys()
	var odd []string
	for k := range meta {
		if !known[k] {
			odd = append(odd, k)
		}
	}
	sort.Strings(odd)
	for _, k := range odd {
		ps = append(ps, Problem{Warning, "unknown_meta", where, "[meta] " + k + " is no metadata (" +
			strings.Join(sortedKeys(known), ", ") + "): it is not read; a value for {{data." + k + "}} goes outside [meta]"})
	}
	return ps
}

// metaKeys are the keys [meta] reads.
func metaKeys() map[string]bool {
	out := map[string]bool{}
	t := reflect.TypeFor[bundle.Meta]()
	for i := range t.NumField() {
		if k, _, _ := strings.Cut(t.Field(i).Tag.Get("toml"), ","); k != "" && k != "-" {
			out[k] = true
		}
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
