package panel

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bruhautomation/openigor/internal/settings"
	"github.com/bruhautomation/openigor/internal/web"
)

// What Home Assistant keeps stands among a device's settings, and what is set there goes to it.
func TestDress(t *testing.T) {
	f := Found{ID: "1", Picks: map[string]Pick{agent: {"select.a", "Igor", []string{"preferred", "Igor"}}, agent2: {"select.b", "preferred", []string{"preferred", "Igor"}}}}
	is := &web.State{Groups: []web.Group{{ID: "voice", Settings: []web.Setting{{Key: "voice.word"}, {Key: "voice.word2", Options: []settings.Option{{Value: ""}, {Value: "a"}, {Value: "b"}}}}},
		{ID: "home", Settings: []web.Setting{{Key: "weather.of", Kind: settings.Text, Value: "weather.gone"}}},
		{ID: "calendar", Settings: []web.Setting{{Key: "calendar.of", Kind: settings.Many, Value: "calendar.a,calendar.gone"}}}}}
	dress(is, f, Lists{"weather.of": {{Value: "weather.home", Name: "Home"}}, "calendar.of": {{Value: "calendar.a", Name: "A"}, {Value: "calendar.b", Name: "B"}}})
	if o := is.Groups[2].Settings[0].Options; len(o) != 3 || o[1].Name != "B" || o[2].Value != "calendar.gone" { // what is chosen is not lost
		t.Errorf("%+v", o)
	}
	v := is.Groups[0].Settings
	if len(v) != 4 || v[1].Key != agent || v[1].Value != "Igor" || v[3].Key != agent2 || v[3].When != "voice.word2=a|b" {
		t.Errorf("%+v", v)
	}
	if w := is.Groups[1].Settings[0]; w.Kind != settings.Choice || len(w.Options) != 2 || w.Options[1].Value != "weather.gone" {
		t.Errorf("%+v", w)
	}
	asked := ""
	p := &Panel{Choose: func(_ context.Context, e, o string) error { asked += e + "=" + o; return nil }}
	own, bad := p.split(context.Background(), f, map[string]any{agent2: "Igor", agent: "nobody", "voice.mute": true})
	if asked != "select.b=Igor" || len(own) != 1 || len(bad) != 1 || bad[agent] == "" {
		t.Error(asked, own, bad)
	}
}

// Home Assistant finds the assistant by its own record of the wake words, so that has to be right.
func TestAgree(t *testing.T) {
	asked := ""
	p := &Panel{Choose: func(_ context.Context, e, o string) error { asked += e + "=" + o + " "; return nil }}
	o := []settings.Option{{Value: "", Name: "None"}, {Value: "hey_igor", Name: "Hey Igor"}, {Value: "alexa", Name: "Alexa"}}
	names := []string{"no_wake_word", "Hey Igor", "Alexa"}
	is := func(a, b string) *web.State {
		return &web.State{Groups: []web.Group{{ID: "voice", Settings: []web.Setting{{Key: "voice.word", Value: a, Options: o}, {Key: "voice.word2", Value: b, Options: o}}}}}
	}
	f := Found{Picks: map[string]Pick{word: {"one", "Hey Igor", names}, word2: {"two", "no_wake_word", names}}}
	p.agree(context.Background(), f, is("hey_igor", ""))
	if asked != "" {
		t.Error("asked for what is so already:", asked)
	}
	p.agree(context.Background(), f, is("hey_igor", "alexa"))
	if asked != "two=Alexa " {
		t.Error(asked)
	}
}

func TestLists(t *testing.T) {
	h := httptest.NewServer(homeAssistant(map[string]string{
		"get_states":                `[{"entity_id":"weather.home","attributes":{"friendly_name":"Home"}},{"entity_id":"light.x"},{"entity_id":"calendar.work","attributes":{"friendly_name":"Work"}},{"entity_id":"calendar.family"}]`,
		"media_source/browse_media": `{"children":[{"title":"photos","media_content_id":"media-source://media_source/local/photos","can_expand":true},{"title":"a.jpg","media_content_id":"media-source://media_source/local/a.jpg"}]}`,
	}))
	defer h.Close()
	l, err := House{URL: "ws" + strings.TrimPrefix(h.URL, "http"), Token: "good"}.Lists(context.Background())
	if err != nil || len(l["weather.of"]) != 1 || l["weather.of"][0].Name != "Home" || len(l["photos.from"]) == 0 || l["photos.from"][0].Value != "photos" {
		t.Errorf("%+v %v", l, err)
	}
	if c := l["calendar.of"]; len(c) != 2 || c[0].Name != "Work" || c[1].Value != "calendar.family" || c[0].Color == "" || c[0].Color == c[1].Color {
		t.Errorf("%+v", c)
	}
}
