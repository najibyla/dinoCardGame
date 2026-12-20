package game

import "testing"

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
	players, ok := view["players"].([]map[string]any)
	if !ok || len(players) != 2 {
		t.Fatalf("vue inattendue : %+v", view["players"])
	}

	if _, has := players[0]["hand"]; !has {
		t.Error("le joueur 1 devrait voir sa propre main")
	}
	if _, has := players[1]["hand"]; has {
		t.Error("la main de l'adversaire ne doit jamais etre envoyee")
	}
	if players[1]["hand_size"] != 1 {
		t.Errorf("hand_size adverse = %v, attendu 1", players[1]["hand_size"])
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
