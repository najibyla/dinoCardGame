// Package game contient l'etat d'une partie et la boucle qui le fait
// avancer. C'est le seul endroit ou les regles s'appliquent : le client
// n'envoie que des intentions, jamais des resultats.
package game

import "time"

// Seat designe une place a la table. Une partie en compte exactement deux
// au jalon 2 ; le type existe pour rendre les index explicites.
type Seat int

const (
	SeatOne Seat = 0
	SeatTwo Seat = 1
	// MaxSeats borne le nombre de joueurs par salon.
	MaxSeats = 2
)

// Phase decrit l'avancement d'une partie. Le serveur refuse toute action
// de jeu tant que la phase n'est pas PhasePlaying.
type Phase string

const (
	PhaseWaiting  Phase = "waiting"  // on attend le second joueur
	PhasePlaying  Phase = "playing"  // la partie est en cours
	PhaseFinished Phase = "finished" // un vainqueur est connu
)

// Card est la representation minimale d'une carte cote serveur. Les
// illustrations et les animations restent cote client : le serveur ne
// manipule que ce dont les regles ont besoin.
type Card struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Attack int    `json:"attack"`
	Health int    `json:"health"`
}

// Player regroupe tout ce que le serveur sait d'un joueur.
type Player struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Seat      Seat      `json:"seat"`
	Hand      []Card    `json:"hand"`
	Board     []Card    `json:"board"`
	Connected bool      `json:"connected"`
	LastSeen  time.Time `json:"-"`
}

// State est l'etat complet d'une partie, celui qui fait autorite. Il n'est
// lu et ecrit que par la goroutine de la partie : aucun verrou n'est donc
// necessaire a l'interieur de ce type.
type State struct {
	Room    string           `json:"room"`
	Phase   Phase            `json:"phase"`
	Turn    Seat             `json:"turn"`
	Players map[Seat]*Player `json:"players"`
	Deck    []Card           `json:"-"` // jamais envoye : le connaitre serait tricher
	Winner  *Seat            `json:"winner,omitempty"`
}

// NewState cree une partie vide, en attente de joueurs.
func NewState(room string) *State {
	return &State{
		Room:    room,
		Phase:   PhaseWaiting,
		Turn:    SeatOne,
		Players: make(map[Seat]*Player, MaxSeats),
	}
}

// FreeSeat renvoie la premiere place libre et un booleen faux si la table
// est pleine.
func (s *State) FreeSeat() (Seat, bool) {
	for seat := SeatOne; seat < MaxSeats; seat++ {
		if _, taken := s.Players[seat]; !taken {
			return seat, true
		}
	}
	return 0, false
}

// IsTurnOf repond a la question que le serveur se pose avant chaque action.
func (s *State) IsTurnOf(seat Seat) bool {
	return s.Phase == PhasePlaying && s.Turn == seat
}

// NextTurn passe la main. Avec deux places, l'alternance suffit ; la
// fonction existe pour que la regle vive a un seul endroit le jour ou le
// nombre de joueurs changera.
func (s *State) NextTurn() {
	s.Turn = (s.Turn + 1) % MaxSeats
}

// ViewFor produit la vue d'un joueur : il voit sa main entiere, mais
// seulement le nombre de cartes de son adversaire. C'est ici que se joue
// l'essentiel de la lutte contre la triche — un client modifie ne peut pas
// afficher ce que le serveur ne lui a jamais envoye.
func (s *State) ViewFor(seat Seat) map[string]any {
	view := map[string]any{
		"room":  s.Room,
		"phase": s.Phase,
		"turn":  s.Turn,
		"you":   seat,
	}
	if s.Winner != nil {
		view["winner"] = *s.Winner
	}

	players := make([]map[string]any, 0, MaxSeats)
	for other := SeatOne; other < MaxSeats; other++ {
		p, ok := s.Players[other]
		if !ok {
			continue
		}
		entry := map[string]any{
			"id":        p.ID,
			"name":      p.Name,
			"seat":      p.Seat,
			"board":     p.Board,
			"connected": p.Connected,
			"hand_size": len(p.Hand),
		}
		if other == seat {
			entry["hand"] = p.Hand // seul le proprietaire voit sa main
		}
		players = append(players, entry)
	}
	view["players"] = players
	return view
}

// HandContains cherche une carte dans la main d'un joueur et renvoie son
// index. Le serveur s'en sert pour verifier qu'une carte jouee existe
// vraiment, au lieu de croire le client sur parole.
func (p *Player) HandContains(cardID string) (int, bool) {
	for i, c := range p.Hand {
		if c.ID == cardID {
			return i, true
		}
	}
	return 0, false
}
