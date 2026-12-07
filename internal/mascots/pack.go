// Package mascots provides themed, animated, interactive pixel-art mascot packs for iroost sessions.
// Each pack lives in a folder as a pack.json manifest so new themes can be added without changing Go code.
// Pokémon remains the default theme through internal/pokemon; mascots supports both Pokémon and the 7 built-in
// packs (birds, cats, space, plants, weather, monsters, ocean) plus user packs under CONFIG/mascots/.
package mascots

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed packs/*/pack.json
var embeddedPacks embed.FS

// BuiltinOrder lists the built-in theme IDs after "pokemon".
var BuiltinOrder = []string{"birds", "cats", "space", "plants", "weather", "monsters", "ocean"}

// State is the visual animation state of a mascot.
type State string

const (
	StateWork      State = "work"
	StateWait      State = "wait"
	StateIdle      State = "idle"
	StateReact     State = "react"
	StateCelebrate State = "celebrate"
	StateSad       State = "sad"
	StatePerk      State = "perk"
)

// Palette maps template pixel codes ('p','s','a','o','e','h','w') to "#RRGGBB" hex colors.
type Palette struct {
	Primary   string `json:"p"`
	Secondary string `json:"s"`
	Accent    string `json:"a"`
	Outline   string `json:"o"`
	Eye       string `json:"e"`
	Highlight string `json:"h"`
	Warm      string `json:"w,omitempty"`
}

// Character is one named mascot inside a theme pack.
type Character struct {
	ID      int     `json:"id"`
	Name    string  `json:"name"`
	Species string  `json:"species"`
	Body    string  `json:"body"`
	Detail  string  `json:"detail,omitempty"`
	Pattern string  `json:"pattern,omitempty"`
	Palette Palette `json:"palette"`
	// Frames allows custom pack.json authors to provide raw 12x20 ASCII pixel frames per state directly.
	Frames map[string][][]string `json:"frames,omitempty"`
}

// Pack is a themed collection of mascot characters loaded from a folder's pack.json.
type Pack struct {
	ID           string              `json:"id"`
	Title        string              `json:"title"`
	ReactionName string              `json:"reaction_name"`
	ReactionVerb string              `json:"reaction_verb"`
	Templates    map[string][]string `json:"templates"`
	Characters   []Character         `json:"characters"`
}

// CharacterByID returns the 1-based character or the zero value and false.
func (p *Pack) CharacterByID(id int) (Character, bool) {
	for _, c := range p.Characters {
		if c.ID == id {
			return c, true
		}
	}
	return Character{}, false
}

// Tag returns the short card tag in text mode (e.g. "#01 pip · robin").
func (c Character) Tag() string {
	first, _, _ := strings.Cut(strings.ToLower(c.Name), " ")
	if first == "" {
		first = strings.ToLower(c.Species)
	}
	if c.Species != "" && !strings.EqualFold(first, c.Species) {
		return fmt.Sprintf("#%02d %s · %s", c.ID, first, strings.ToLower(c.Species))
	}
	return fmt.Sprintf("#%02d %s", c.ID, first)
}

// Registry holds all loaded mascot packs (built-in + optional user packs from CONFIG/mascots).
type Registry struct {
	order []string
	packs map[string]*Pack
}

// LoadRegistry loads all embedded built-in packs and overlays any custom packs found under customDir.
func LoadRegistry(customDir string) (*Registry, error) {
	r := &Registry{packs: map[string]*Pack{}}
	for _, id := range BuiltinOrder {
		data, err := embeddedPacks.ReadFile(filepath.ToSlash(filepath.Join("packs", id, "pack.json")))
		if err != nil {
			return nil, fmt.Errorf("read builtin pack %s: %w", id, err)
		}
		p, err := parsePack(data)
		if err != nil {
			return nil, fmt.Errorf("parse builtin pack %s: %w", id, err)
		}
		r.add(p)
	}
	if customDir != "" {
		if entries, err := os.ReadDir(customDir); err == nil {
			var names []string
			for _, ent := range entries {
				if ent.IsDir() {
					names = append(names, ent.Name())
				}
			}
			slices.Sort(names)
			for _, name := range names {
				p, err := LoadPackDir(filepath.Join(customDir, name))
				if err != nil {
					continue // ignore incomplete user folders
				}
				r.add(p)
			}
		}
	}
	return r, nil
}

// LoadPackDir reads a pack from dir/pack.json.
func LoadPackDir(dir string) (*Pack, error) {
	data, err := os.ReadFile(filepath.Join(dir, "pack.json"))
	if err != nil {
		return nil, err
	}
	p, err := parsePack(data)
	if err != nil {
		return nil, err
	}
	if p.ID == "" {
		p.ID = filepath.Base(dir)
	}
	return p, nil
}

// LoadPackFS reads a pack from any fs.FS (used in tests and embedded packs).
func LoadPackFS(fsys fs.FS, path string) (*Pack, error) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil, err
	}
	return parsePack(data)
}

func parsePack(data []byte) (*Pack, error) {
	var p Pack
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	if p.ID == "" {
		return nil, fmt.Errorf("pack missing id")
	}
	if len(p.Characters) == 0 {
		return nil, fmt.Errorf("pack %s has no characters", p.ID)
	}
	return &p, nil
}

func (r *Registry) add(p *Pack) {
	if _, exists := r.packs[p.ID]; !exists {
		r.order = append(r.order, p.ID)
	}
	r.packs[p.ID] = p
}

// IDs returns all registered pack IDs in display order (excluding "pokemon").
func (r *Registry) IDs() []string { return slices.Clone(r.order) }

// Pack returns the pack by ID, or nil when not found.
func (r *Registry) Pack(id string) *Pack { return r.packs[id] }

// DefaultRegistry is the embedded built-in registry (loaded once on demand).
var defaultRegistry, _ = LoadRegistry("")

// Default returns the built-in pack registry.
func Default() *Registry { return defaultRegistry }
