package settings

import (
	"regexp"
	"slices"
)

var ownFace = regexp.MustCompile(`^own-[a-z0-9][a-z0-9-]{0,39}$`)

// OwnFace says whether that is the name of a face or a theme the owner brought: see internal/face.
func OwnFace(id string) bool { return ownFace.MatchString(id) }

// OfferOwn adds the owner's own faces and themes to the choices they are for. A setting whose choice is gone goes
// back to how it began.
func (s *Store) OfferOwn(of func(use string) []Option) {
	var gone []string
	s.mu.Lock()
	for i := range s.defs {
		d := &s.defs[i]
		if d.Mine == "" {
			continue
		}
		own := of(d.Mine)
		d.Options = append(slices.DeleteFunc(slices.Clone(d.Options), func(o Option) bool { return OwnFace(o.Value) }), own...)
		if v, _ := s.is[d.Key].(string); OwnFace(v) && !slices.ContainsFunc(own, func(o Option) bool { return o.Value == v }) {
			gone = append(gone, d.Key)
		}
	}
	s.mu.Unlock()
	for _, k := range gone {
		_ = s.Set(k, s.Default(k))
	}
}
