package face

import (
	"errors"
	"fmt"
	"slices"

	"github.com/bruhautomation/igor/internal/settings"
)

// Builtin is something of the gallery that comes with Igor: every device has it already, and it is chosen by its
// settings. Beside it there may be a face.json or a theme.json, which is the same drawn from parts, for a copy.
type Builtin struct {
	Igor int            `json:"igor"`
	Name string         `json:"name"`
	Use  []string       `json:"use"` // of a face: home or screensaver
	Set  map[string]any `json:"set"`
}

// ReadBuiltin reads one, and says what is wrong with it.
func ReadBuiltin(doc []byte) (*Builtin, error) {
	b := &Builtin{}
	if err := strict(doc, b); err != nil {
		return nil, err
	}
	if err := begins(b.Igor, b.Name); err != nil {
		return nil, err
	}
	for _, u := range b.Use {
		if u != "home" && u != "screensaver" {
			return nil, fmt.Errorf(`"use" cannot be %q`, u)
		}
	}
	if len(b.Set) == 0 {
		return nil, errors.New(`there is nothing in "set"`)
	}
	for k, v := range b.Set {
		i := slices.IndexFunc(settings.List, func(d settings.Def) bool { return d.Key == k })
		if i < 0 {
			return nil, fmt.Errorf("there is no setting %q", k)
		}
		if d := settings.List[i]; d.Kind == settings.Choice && !slices.ContainsFunc(d.Options, func(o settings.Option) bool { return o.Value == v }) {
			return nil, fmt.Errorf("the setting %s cannot be %v", k, v)
		}
	}
	return b, nil
}
