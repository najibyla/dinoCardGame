package hub

import (
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/najibyla/dinoCardGame/internal/game"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Un salon cree doit etre retrouvable par son code.
func TestCreateThenGet(t *testing.T) {
	h := New(testLogger(), game.Rules{})
	room, err := h.Create()
	if err != nil {
		t.Fatalf("Create a echoue : %v", err)
	}
	defer room.Close()

	if len(room.Code) != codeLength {
		t.Errorf("code = %q, attendu %d caracteres", room.Code, codeLength)
	}
	if got, ok := h.Get(room.Code); !ok || got != room {
		t.Error("le salon cree est introuvable par son code")
	}
}

// Un joueur qui tape son code en minuscules doit arriver au bon endroit.
func TestGetIsCaseInsensitive(t *testing.T) {
	h := New(testLogger(), game.Rules{})
	room, _ := h.Create()
	defer room.Close()

	if _, ok := h.Get(strings.ToLower(room.Code)); !ok {
		t.Error("le code en minuscules devrait etre accepte")
	}
	if _, ok := h.Get("  " + room.Code + "  "); !ok {
		t.Error("les espaces autour du code devraient etre ignores")
	}
}

// Un code inconnu ne doit rien renvoyer.
func TestGetUnknown(t *testing.T) {
	h := New(testLogger(), game.Rules{})
	if _, ok := h.Get("ZZZZ"); ok {
		t.Error("un code inexistant a ete resolu")
	}
}

// Supprimer un salon le retire du registre.
func TestRemove(t *testing.T) {
	h := New(testLogger(), game.Rules{})
	room, _ := h.Create()
	h.Remove(room.Code)

	if h.Count() != 0 {
		t.Errorf("Count = %d, attendu 0", h.Count())
	}
	if _, ok := h.Get(room.Code); ok {
		t.Error("le salon supprime est encore accessible")
	}
}

// Les codes doivent etre uniques, y compris sous creations concurrentes :
// c'est la raison d'etre du mutex du hub.
func TestConcurrentCreateProducesUniqueCodes(t *testing.T) {
	h := New(testLogger(), game.Rules{})
	const n = 50

	var wg sync.WaitGroup
	codes := make(chan string, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			room, err := h.Create()
			if err != nil {
				t.Errorf("Create a echoue : %v", err)
				return
			}
			codes <- room.Code
		}()
	}
	wg.Wait()
	close(codes)

	seen := make(map[string]bool, n)
	for code := range codes {
		if seen[code] {
			t.Fatalf("code %q attribue deux fois", code)
		}
		seen[code] = true
	}
	if h.Count() != n {
		t.Errorf("Count = %d, attendu %d", h.Count(), n)
	}
}

// L'alphabet ne doit contenir aucun caractere ambigu : un code se recopie
// a la main ou se dicte a voix haute.
func TestCodeAlphabetHasNoAmbiguousChars(t *testing.T) {
	for _, bad := range []rune{'I', 'O', '0', '1'} {
		if strings.ContainsRune(codeAlphabet, bad) {
			t.Errorf("l'alphabet contient le caractere ambigu %q", bad)
		}
	}
}
