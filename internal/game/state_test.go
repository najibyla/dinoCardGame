package game

import (
	"encoding/json"
	"testing"
)

// Les places se remplissent dans l'ordre, puis la table est pleine.
func TestFreeSeat(t *testing.T) {
	s := NewState("TEST")

	seat, ok := s.FreeSeat()
	if !ok || seat != SeatOne {
		t.Fatalf("premiere place = %d (ok=%v), attendu %d", seat, ok, SeatOne)
	}
	s.Players[SeatOne] = &Player{Seat: SeatOne}

	seat, ok = s.FreeSeat()
	if !ok || seat != SeatTwo {
		t.Fatalf("deuxieme place = %d (ok=%v), attendu %d", seat, ok, SeatTwo)
	}
	s.Players[SeatTwo] = &Player{Seat: SeatTwo}

	if _, ok = s.FreeSeat(); ok {
		t.Error("une troisieme place a ete attribuee alors que la table est pleine")
	}
}

// Tant que la partie n'est pas commencee, personne n'a la main.
func TestIsTurnOfRequiresPlayingPhase(t *testing.T) {
	s := NewState("TEST")
	if s.IsTurnOf(SeatOne) {
		t.Error("le joueur 1 a la main alors que la phase est waiting")
	}
	s.Phase = PhasePlaying
	if !s.IsTurnOf(SeatOne) {
		t.Error("le joueur 1 devrait avoir la main une fois la partie lancee")
	}
	if s.IsTurnOf(SeatTwo) {
		t.Error("le joueur 2 ne devrait pas avoir la main au premier tour")
	}
}

// L'alternance revient au point de depart apres deux passages.
func TestNextTurnAlternates(t *testing.T) {
	s := NewState("TEST")
	s.NextTurn()
	if s.Turn != SeatTwo {
		t.Fatalf("tour = %d, attendu %d", s.Turn, SeatTwo)
	}
	s.NextTurn()
	if s.Turn != SeatOne {
		t.Fatalf("tour = %d, attendu %d", s.Turn, SeatOne)
	}
}

// Le point le plus important du paquet : un joueur voit sa main, et
// seulement le nombre de cartes de son adversaire.
func TestViewForHidesOpponentHand(t *testing.T) {
	s := NewState("TEST")
	s.Phase = PhasePlaying
	s.Players[SeatOne] = &Player{ID: "p0", Seat: SeatOne, Hand: []Card{{ID: "a"}, {ID: "b"}}}
	s.Players[SeatTwo] = &Player{ID: "p1", Seat: SeatTwo, Hand: []Card{{ID: "secret"}}}

	view := s.ViewFor(SeatOne)
	if len(view.Players) != MaxSeats {
		t.Fatalf("vue a %d joueurs, attendu %d", len(view.Players), MaxSeats)
	}
	if view.You != int(SeatOne) {
		t.Errorf("You = %d, attendu %d", view.You, SeatOne)
	}

	me, them := view.Players[0], view.Players[1]
	if me.Hand == nil || len(*me.Hand) != 2 {
		t.Error("le joueur 1 devrait voir ses deux cartes")
	}
	if them.Hand != nil {
		t.Error("la main de l'adversaire ne doit jamais etre envoyee")
	}
	if them.HandSize != 1 {
		t.Errorf("HandSize adverse = %d, attendu 1", them.HandSize)
	}
}

// Le champ hand doit disparaitre du JSON pour l'adversaire, et valoir []
// pour soi-meme : c'est la difference entre "tu ne sais pas" et "sa main
// est vide".
func TestViewForJSONOmitsOpponentHand(t *testing.T) {
	s := NewState("TEST")
	s.Phase = PhasePlaying
	s.Players[SeatOne] = &Player{ID: "p0", Seat: SeatOne}
	s.Players[SeatTwo] = &Player{ID: "p1", Seat: SeatTwo}

	raw, err := json.Marshal(s.ViewFor(SeatOne))
	if err != nil {
		t.Fatalf("serialisation : %v", err)
	}
	var decoded struct {
		Players []map[string]json.RawMessage `json:"players"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("relecture : %v", err)
	}
	if _, ok := decoded.Players[0]["hand"]; !ok {
		t.Error("le champ hand devrait etre present pour soi-meme, meme vide")
	}
	if _, ok := decoded.Players[1]["hand"]; ok {
		t.Error("le champ hand ne devrait pas apparaitre pour l'adversaire")
	}
}

// Une carte absente de la main ne doit pas etre trouvee : c'est ce controle
// qui empeche de jouer une carte qu'on ne possede pas.
func TestHandContains(t *testing.T) {
	p := &Player{Hand: []Card{{ID: "raptor"}, {ID: "trex"}}}

	if idx, ok := p.HandContains("trex"); !ok || idx != 1 {
		t.Errorf("HandContains(trex) = (%d, %v), attendu (1, true)", idx, ok)
	}
	if _, ok := p.HandContains("dragon"); ok {
		t.Error("une carte absente a ete trouvee dans la main")
	}
}
