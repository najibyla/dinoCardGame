package game

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
)

// CardDef decrit un modele de carte tel qu'il figure dans un fichier de
// paquet. Le serveur ne connait aucune carte en dur : tout vient de ce
// fichier, ce qui permet de changer de jeu sans recompiler, et de garder
// hors du depot des donnees qui ne s'y pretent pas.
type CardDef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Qty      int    `json:"qty"`
	Strength int    `json:"strength"`
	CostFood int    `json:"cost_food,omitempty"`
	CostAmi  int    `json:"cost_ami,omitempty"`
}

// DeckFile est le format attendu : un nom, et la liste des modeles.
type DeckFile struct {
	Name  string    `json:"name"`
	Cards []CardDef `json:"cards"`
}

// Deck est une pioche. Les cartes sont tirees par le haut, c'est-a-dire la
// fin de la tranche : retirer le dernier element ne deplace rien en
// memoire, contrairement au retrait du premier.
type Deck struct {
	cards []Card
}

// LoadDeck lit un fichier de paquet et developpe chaque modele en autant
// d'exemplaires que sa quantite l'indique.
func LoadDeck(r io.Reader) (*Deck, error) {
	var file DeckFile
	if err := json.NewDecoder(r).Decode(&file); err != nil {
		return nil, fmt.Errorf("game: lecture du paquet: %w", err)
	}
	if len(file.Cards) == 0 {
		return nil, fmt.Errorf("game: paquet vide")
	}

	seen := make(map[string]bool, len(file.Cards))
	deck := &Deck{}
	for _, def := range file.Cards {
		if def.ID == "" {
			return nil, fmt.Errorf("game: carte sans identifiant dans %q", file.Name)
		}
		// Deux modeles de meme identifiant rendraient les exemplaires
		// ambigus, et donc le controle "cette carte est-elle dans ta main"
		// faux. Mieux vaut refuser le fichier que jouer avec.
		if seen[def.ID] {
			return nil, fmt.Errorf("game: identifiant %q en double", def.ID)
		}
		seen[def.ID] = true

		qty := def.Qty
		if qty <= 0 {
			qty = 1 // une quantite absente vaut un exemplaire
		}
		for i := 1; i <= qty; i++ {
			deck.cards = append(deck.cards, Card{
				ID:       fmt.Sprintf("%s#%d", def.ID, i),
				DefID:    def.ID,
				Name:     def.Name,
				Strength: def.Strength,
				CostFood: def.CostFood,
				CostAmi:  def.CostAmi,
			})
		}
	}
	return deck, nil
}

// Shuffle melange par Fisher-Yates. La source aleatoire est crypto/rand :
// un melange previsible laisserait un joueur deduire la pioche adverse, ce
// qui est exactement le genre de triche que ce serveur existe pour empecher.
func (d *Deck) Shuffle() error {
	for i := len(d.cards) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return fmt.Errorf("game: melange: %w", err)
		}
		j := n.Int64()
		d.cards[i], d.cards[j] = d.cards[j], d.cards[i]
	}
	return nil
}

// Draw retire la carte du dessus. Le booleen vaut faux si la pioche est
// epuisee, cas que l'appelant doit traiter plutot que de recevoir une
// carte vide.
func (d *Deck) Draw() (Card, bool) {
	if len(d.cards) == 0 {
		return Card{}, false
	}
	top := d.cards[len(d.cards)-1]
	d.cards = d.cards[:len(d.cards)-1]
	return top, true
}

// DrawN tire jusqu'a n cartes et renvoie ce qu'elle a pu obtenir. Une
// pioche a court ne provoque pas d'erreur : la partie continue avec moins
// de cartes, c'est au jeu de decider si cela met fin a la partie.
func (d *Deck) DrawN(n int) []Card {
	out := make([]Card, 0, n)
	for i := 0; i < n; i++ {
		card, ok := d.Draw()
		if !ok {
			break
		}
		out = append(out, card)
	}
	return out
}

// Len renvoie le nombre de cartes restantes.
func (d *Deck) Len() int { return len(d.cards) }

// Rules rassemble ce qui ne change pas d'une partie a l'autre. Le paquet
// est partage en lecture seule : chaque salle en fait sa propre copie
// melangee, pour que deux parties simultanees ne se volent pas des cartes.
type Rules struct {
	Deck     *Deck
	HandSize int
}

// Copy duplique la pioche. Indispensable : sans cela, la premiere partie
// viderait le paquet de toutes les suivantes.
func (d *Deck) Copy() *Deck {
	out := &Deck{cards: make([]Card, len(d.cards))}
	copy(out.cards, d.cards)
	return out
}
