package panel

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// BrainPort is where another app that manages the house, such as brAIn, finds this one. It is open on Home
// Assistant's own app network only, and to nobody without the key. Nothing here needs such an app.
const BrainPort = 8097

//go:embed guide.md
var guide []byte

// Brain is everything the page can do, for another app that shows the key.
func (p *Panel) Brain() http.Handler {
	mux := p.routes()
	p.looking(mux)
	mux.HandleFunc("GET /api/guide", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		_, _ = w.Write(guide)
	})
	mux.HandleFunc("GET /api/version", func(w http.ResponseWriter, _ *http.Request) { answer(w, map[string]string{"version": p.Version}) })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		key := p.kept.Brain
		p.mu.Unlock()
		is, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		a, b := sha256.Sum256([]byte(is)), sha256.Sum256([]byte(key))
		if !ok || key == "" || subtle.ConstantTimeCompare(a[:], b[:]) != 1 {
			refuse(w, http.StatusUnauthorized, "The key is missing or wrong. It is Igor's option brain_key.")
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			refuse(w, http.StatusNotFound, "There is nothing here. GET /api/guide says what there is.")
			return
		}
		mux.ServeHTTP(&plain{ResponseWriter: w}, r)
	})
}

func refuse(w http.ResponseWriter, code int, why string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": why})
}

// plain has what is refused in words said as JSON, as the rest is.
type plain struct {
	http.ResponseWriter
	turned bool
}

func (w *plain) WriteHeader(code int) {
	if w.turned = code >= 400 && strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain"); w.turned {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Del("Content-Length")
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *plain) Write(b []byte) (int, error) {
	if w.turned {
		j, _ := json.Marshal(map[string]string{"error": strings.TrimSpace(string(b))})
		_, err := w.ResponseWriter.Write(j)
		return len(b), err
	}
	return w.ResponseWriter.Write(b)
}

// Offer puts the key among the app's own options, where the Supervisor shows it to apps that may manage
// others, and to nobody else.
func (p *Panel) Offer(ctx context.Context, supervisor, token string) error {
	p.mu.Lock()
	if p.kept.Brain == "" {
		b := make([]byte, 24)
		_, _ = rand.Read(b)
		p.kept.Brain = hex.EncodeToString(b)
		p.keep()
	}
	key := p.kept.Brain
	p.mu.Unlock()
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	call := func(method, path string, body []byte) ([]byte, error) {
		r, err := http.NewRequestWithContext(ctx, method, supervisor+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			return nil, err
		}
		defer a.Body.Close()
		b, err := io.ReadAll(io.LimitReader(a.Body, 1<<20))
		if err == nil && a.StatusCode != http.StatusOK {
			err = fmt.Errorf("the Supervisor answered %d", a.StatusCode)
		}
		return b, err
	}
	b, err := call(http.MethodGet, "/addons/self/info", nil)
	if err != nil {
		return err
	}
	var is struct {
		Data struct {
			Options map[string]any `json:"options"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &is); err != nil {
		return errors.New("the Supervisor's answer could not be read")
	}
	if is.Data.Options == nil {
		is.Data.Options = map[string]any{}
	}
	if is.Data.Options["brain_key"] == key {
		return nil
	}
	is.Data.Options["brain_key"] = key
	b, _ = json.Marshal(map[string]any{"options": is.Data.Options})
	_, err = call(http.MethodPost, "/addons/self/options", b)
	return err
}
