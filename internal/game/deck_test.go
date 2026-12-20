package game

import (
	"strings"
	"testing"
)

const sampleJSON = `{
	"name": "test",
	"cards": [
		{"id": "alpha", "name": "Alpha", "qty": 3, "strength": 1, "cost_ami": 2},
		{"id": "beta",  "name": "Beta",  "qty": 1, "strength": 2, "cost_food": 3}
	]
}`

// Les quantites sont developpees en exemplaires distincts.
func TestLoadDeckExpandsQuantities(t *testing.T) {
	deck, err := LoadDeck(strings.NewReader(sampleJSON))
	if err != nil {
		t.Fatalf("LoadDeck a echoue : %v", err)
	}
	if deck.Len() != 4 {
		t.Fatalf("Len = %d, attendu 4 (3 alpha + 1 beta)", deck.Len())
	}

	// Chaque exemplaire doit porter un identifiant unique, sans quoi jouer
	// une carte en defausserait plusieurs.
	seen := make(map[string]bool)
	for {
		card, ok := deck.Draw()
		if !ok {
			break
		}
		if seen[card.ID] {
			t.Fatalf("identifiant d'exemplaire %q en double", card.ID)
		}
		seen[card.ID] = true
		if card.DefID != "alpha" && card.DefID != "beta" {
			t.Errorf("DefID inattendu : %q", card.DefID)
		}
	}
	if !seen["alpha#1"] || !seen["alpha#3"] || !seen["beta#1"] {
		t.Errorf("identifiants attendus absents : %v", seen)
	}
}

// Les attributs du modele sont recopies sur chaque exemplaire.
func TestLoadDeckCopiesStats(t *testing.T) {
	deck, _ := LoadDeck(strings.NewReader(sampleJSON))
	for {
		card, ok := deck.Draw()
		if !ok {
			break
		}
		if card.DefID == "beta" {
			if card.Strength != 2 || card.CostFood != 3 {
				t.Errorf("beta = %+v, attendu strength 2 et cost_food 3", card)
			}
		}
	}
}

// Une quantite absente ou nulle vaut un exemplaire.
func TestLoadDeckDefaultQuantity(t *testing.T) {
	deck, err := LoadDeck(strings.NewReader(`{"cards":[{"id":"solo","name":"Solo"}]}`))
	if err != nil {
		t.Fatalf("LoadDeck a echoue : %v", err)
	}
	if deck.Len() != 1 {
		t.Errorf("Len = %d, attendu 1", deck.Len())
	}
}

// Deux modeles de meme identifiant rendraient le controle "cette carte
// est-elle dans ta main" ambigu : le fichier doit etre refuse.
func TestLoadDeckRejectsDuplicateID(t *testing.T) {
	_, err := LoadDeck(strings.NewReader(`{"cards":[
		{"id":"x","name":"X"},
		{"id":"x","name":"X bis"}
	]}`))
	if err == nil {
		t.Fatal("un identifiant en double a ete accepte")
	}
}

// Un paquet vide ou une carte sans identifiant sont des erreurs.
func TestLoadDeckRejectsInvalid(t *testing.T) {
	cases := map[string]string{
		"paquet vide":   `{"cards":[]}`,
		"carte sans id": `{"cards":[{"name":"X"}]}`,
		"JSON tronque":  `{"cards":[`,
	}
	for name, body := range cases {
		if _, err := LoadDeck(strings.NewReader(body)); err == nil {
			t.Errorf("%s : erreur attendue", name)
		}
	}
}

// Le melange conserve exactement les memes cartes : il en perd aucune et
// n'en invente aucune.
func TestShufflePreservesCards(t *testing.T) {
	deck, _ := LoadDeck(strings.NewReader(sampleJSON))
	before := make(map[string]bool)
	for _, c := range deck.cards {
		before[c.ID] = true
	}

	if err := deck.Shuffle(); err != nil {
		t.Fatalf("Shuffle a echoue : %v", err)
	}
	if deck.Len() != len(before) {
		t.Fatalf("Len = %d apres melange, attendu %d", deck.Len(), len(before))
	}
	for _, c := range deck.cards {
		if !before[c.ID] {
			t.Errorf("carte %q apparue apres melange", c.ID)
		}
		delete(before, c.ID)
	}
	if len(before) != 0 {
		t.Errorf("cartes disparues au melange : %v", before)
	}
}

// Le melange doit effectivement changer l'ordre. Sur un paquet de 30
// cartes, obtenir deux fois le meme ordre par hasard est impossible en
// pratique ; si le test echoue, Shuffle ne melange pas.
func TestShuffleChangesOrder(t *testing.T) {
	build := func() *Deck {
		d, _ := LoadDeck(strings.NewReader(`{"cards":[{"id":"c","name":"C","qty":30}]}`))
		return d
	}
	reference := build()
	shuffled := build()
	if err := shuffled.Shuffle(); err != nil {
		t.Fatalf("Shuffle a echoue : %v", err)
	}

	identical := true
	for i := range reference.cards {
		if reference.cards[i].ID != shuffled.cards[i].ID {
			identical = false
			break
		}
	}
	if identical {
		t.Error("l'ordre est inchange apres melange")
	}
}

// Copy doit isoler les paquets : sans cela, la premiere partie viderait
// le paquet de toutes les suivantes.
func TestCopyIsIndependent(t *testing.T) {
	original, _ := LoadDeck(strings.NewReader(sampleJSON))
	clone := original.Copy()

	clone.DrawN(clone.Len())
	if clone.Len() != 0 {
		t.Fatalf("la copie devrait etre vide, Len = %d", clone.Len())
	}
	if original.Len() != 4 {
		t.Errorf("l'original a ete affecte : Len = %d, attendu 4", original.Len())
	}
}

// Une pioche epuisee rend ce qu'elle peut, sans erreur.
func TestDrawNOnShortDeck(t *testing.T) {
	deck, _ := LoadDeck(strings.NewReader(sampleJSON))
	got := deck.DrawN(10)
	if len(got) != 4 {
		t.Errorf("DrawN(10) a rendu %d cartes, attendu 4", len(got))
	}
	if _, ok := deck.Draw(); ok {
		t.Error("Draw sur une pioche vide devrait renvoyer false")
	}
}
