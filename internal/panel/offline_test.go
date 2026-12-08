package panel

import (
	"strings"
	"testing"
	"time"
)

func TestAPokemonOnAnOfflineMachineSleeps(t *testing.T) {
	h, w := open(t, func(w *fakeWorld) {
		themed("sprite")(w)
		w.pets.Blocks[25] = Sprite{Awake: []string{"PIKAPIKAPI", "KAPIKAPIKA", "PIKAPIKAPI"}, Asleep: []string{"ZZZZZZZZZZ", "zzzzzzzzzz", "ZZZZZZZZZZ"}}
	})
	if !strings.Contains(h.screen(), "PIKAPIKAPI") || strings.Contains(h.screen(), "ZZZZZZZZZZ") {
		t.Fatalf("online and working: awake\n%s", h.screen())
	}
	w.fail["fx"] = true
	w.now = w.now.Add(2 * time.Minute)
	h.key("r")
	h.settle()
	if !strings.Contains(h.screen(), "ZZZZZZZZZZ") || strings.Contains(h.screen(), "PIKAPIKAPI") {
		t.Fatalf("its machine is gone: asleep\n%s", h.screen())
	}
	if !strings.Contains(h.screen(), "zZz") {
		t.Fatalf("and the card says so\n%s", h.screen())
	}
}
