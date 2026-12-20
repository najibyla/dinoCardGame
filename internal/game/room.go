package game

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/najibyla/dinoCardGame/internal/protocol"
)

// Client est ce que la salle attend d'une connexion. L'interface evite a
// game de dependre du paquet transport, et surtout elle rend la salle
// testable sans ouvrir de socket.
type Client interface {
	WriteMessage(t protocol.Type, payload any) error
	Close() error
}

// Command est une intention envoyee par un joueur, acheminee jusqu'a la
// goroutine de la salle. Rien d'autre ne franchit cette frontiere : l'etat
// n'est jamais touche depuis l'exterieur.
type Command struct {
	Seat    Seat
	Message protocol.Envelope
}

// join et leave transitent par les memes canaux que les commandes, pour
// que l'ordre des evenements soit celui du reseau et non celui de
// l'ordonnanceur.
type joinRequest struct {
	name   string
	client Client
	result chan joinResult
}

type joinResult struct {
	seat Seat
	id   string
	err  error
}

type leaveRequest struct {
	seat Seat
}

// Room possede l'etat d'une partie et l'unique goroutine qui le modifie.
// C'est le coeur du choix d'architecture : une seule goroutine proprietaire
// signifie zero mutex sur la logique de jeu, et donc zero course de donnees
// possible sur les regles.
type Room struct {
	Code string

	state   *State
	clients map[Seat]Client

	commands chan Command
	joins    chan joinRequest
	leaves   chan leaveRequest
	done     chan struct{}

	rules Rules
	log   *slog.Logger
}

// NewRoom cree une salle et demarre sa goroutine. La salle recoit sa
// propre copie melangee du paquet : deux parties simultanees ne doivent
// pas se disputer les memes cartes.
func NewRoom(code string, rules Rules, log *slog.Logger) *Room {
	r := &Room{
		Code:     code,
		rules:    rules,
		state:    NewState(code),
		clients:  make(map[Seat]Client, MaxSeats),
		commands: make(chan Command, 16),
		joins:    make(chan joinRequest),
		leaves:   make(chan leaveRequest, MaxSeats),
		done:     make(chan struct{}),
		log:      log.With("room", code),
	}
	if rules.Deck != nil {
		r.state.Deck = rules.Deck.Copy()
		if err := r.state.Deck.Shuffle(); err != nil {
			// Un melange rate signifie que crypto/rand est indisponible :
			// jouer avec une pioche previsible serait pire que refuser.
			r.log.Error("melange impossible", "err", err)
			r.state.Deck = nil
		}
	}
	go r.run()
	return r
}

// Join inscrit un joueur. L'appel bloque jusqu'a ce que la goroutine de la
// salle ait repondu, ce qui garantit qu'aucune place n'est attribuee deux
// fois meme si deux clients arrivent au meme instant.
func (r *Room) Join(name string, c Client) (Seat, string, error) {
	res := make(chan joinResult, 1)
	select {
	case r.joins <- joinRequest{name: name, client: c, result: res}:
	case <-r.done:
		return 0, "", fmt.Errorf("salle %s fermee", r.Code)
	}
	out := <-res
	return out.seat, out.id, out.err
}

// Submit depose une intention. Elle ne bloque pas si la salle est saturee :
// un client qui inonde le serveur voit ses messages rejetes plutot que de
// ralentir la partie des autres.
func (r *Room) Submit(cmd Command) error {
	select {
	case r.commands <- cmd:
		return nil
	case <-r.done:
		return fmt.Errorf("salle %s fermee", r.Code)
	default:
		return fmt.Errorf("salle %s saturee", r.Code)
	}
}

// Leave signale un depart. Le joueur reste a sa place, marque deconnecte :
// au jalon 4, cela permettra une reconnexion sans perdre la partie.
func (r *Room) Leave(seat Seat) {
	select {
	case r.leaves <- leaveRequest{seat: seat}:
	case <-r.done:
	}
}

// Close arrete la salle.
func (r *Room) Close() {
	select {
	case <-r.done:
	default:
		close(r.done)
	}
}

// run est l'unique goroutine autorisee a toucher r.state et r.clients.
func (r *Room) run() {
	for {
		select {
		case <-r.done:
			return
		case req := <-r.joins:
			r.handleJoin(req)
		case req := <-r.leaves:
			r.handleLeave(req)
		case cmd := <-r.commands:
			r.handleCommand(cmd)
		}
	}
}

func (r *Room) handleJoin(req joinRequest) {
	seat, ok := r.state.FreeSeat()
	if !ok {
		req.result <- joinResult{err: fmt.Errorf("salle %s complete", r.Code)}
		return
	}

	id := fmt.Sprintf("%s-p%d", r.Code, int(seat))
	r.state.Players[seat] = &Player{
		ID:        id,
		Name:      req.name,
		Seat:      seat,
		Hand:      []Card{},
		Board:     []Card{},
		Connected: true,
		LastSeen:  time.Now(),
	}
	r.clients[seat] = req.client

	// La partie demarre d'elle-meme des que la table est pleine.
	if len(r.state.Players) == MaxSeats {
		r.dealOpeningHands()
		r.state.Phase = PhasePlaying
	}

	r.log.Info("joueur entre", "seat", int(seat), "name", req.name)

	// L'ordre compte : le client doit connaitre sa place avant de recevoir
	// un etat qui s'y refere. Emettre les deux messages depuis cette
	// goroutine, seule proprietaire des clients, rend cet ordre certain —
	// le laisser au serveur creerait une course avec la diffusion.
	r.sendTo(seat, protocol.TypeJoined, protocol.JoinedPayload{
		Room:     r.Code,
		PlayerID: id,
		Seat:     int(seat),
	})
	req.result <- joinResult{seat: seat, id: id}
	r.broadcastState()
}

func (r *Room) handleLeave(req leaveRequest) {
	if p, ok := r.state.Players[req.seat]; ok {
		p.Connected = false
	}
	delete(r.clients, req.seat)
	r.log.Info("joueur parti", "seat", int(req.seat))
	r.broadcastState()
}

// handleCommand applique une intention apres l'avoir validee. Toute action
// refusee donne une erreur au seul joueur concerne, jamais une diffusion.
func (r *Room) handleCommand(cmd Command) {
	switch cmd.Message.Type {
	case protocol.TypePing:
		r.sendTo(cmd.Seat, protocol.TypePong, nil)

	case protocol.TypeEndTurn:
		if !r.state.IsTurnOf(cmd.Seat) {
			r.refuse(cmd.Seat, "not_your_turn")
			return
		}
		// Piocher a la fin de son tour, pas au debut du suivant : le
		// joueur voit sa nouvelle carte pendant que l'adversaire reflechit.
		r.drawFor(cmd.Seat, 1)
		r.state.NextTurn()
		r.broadcastState()

	case protocol.TypePlayCard:
		r.handlePlayCard(cmd)

	default:
		// Un type inconnu ou reserve au serveur ne ferme pas la connexion :
		// un client plus recent peut envoyer ce que cette version ignore.
		r.refuse(cmd.Seat, "unsupported_message")
	}
}

func (r *Room) handlePlayCard(cmd Command) {
	if !r.state.IsTurnOf(cmd.Seat) {
		r.refuse(cmd.Seat, "not_your_turn")
		return
	}
	payload, err := protocol.DecodePayload[protocol.PlayCardPayload](cmd.Message)
	if err != nil {
		r.refuse(cmd.Seat, "malformed_payload")
		return
	}
	player := r.state.Players[cmd.Seat]
	if player == nil {
		r.refuse(cmd.Seat, "unknown_player")
		return
	}

	// Le client a envoye un identifiant ; le serveur verifie que la carte
	// est reellement dans cette main. C'est la ligne qui empeche de jouer
	// une carte qu'on ne possede pas.
	idx, ok := player.HandContains(payload.CardID)
	if !ok {
		r.refuse(cmd.Seat, "card_not_in_hand")
		return
	}

	card := player.Hand[idx]
	player.Hand = append(player.Hand[:idx], player.Hand[idx+1:]...)
	player.Board = append(player.Board, card)
	r.broadcastState()
}

// dealOpeningHands distribue la main de depart a chaque joueur, a tour de
// role plutot que main par main — comme on distribue a une vraie table, et
// pour qu'une pioche trop courte penalise les deux joueurs egalement.
func (r *Room) dealOpeningHands() {
	if r.state.Deck == nil || r.rules.HandSize <= 0 {
		return
	}
	for i := 0; i < r.rules.HandSize; i++ {
		for seat := SeatOne; seat < MaxSeats; seat++ {
			r.drawFor(seat, 1)
		}
	}
	r.log.Info("mains distribuees", "hand", r.rules.HandSize, "deck_left", r.state.Deck.Len())
}

// drawFor fait piocher un joueur. Une pioche epuisee est signalee une fois
// et n'interrompt pas la partie.
func (r *Room) drawFor(seat Seat, n int) {
	player := r.state.Players[seat]
	if player == nil || r.state.Deck == nil {
		return
	}
	drawn := r.state.Deck.DrawN(n)
	if len(drawn) < n {
		r.log.Info("pioche epuisee", "seat", int(seat), "demande", n, "obtenu", len(drawn))
	}
	player.Hand = append(player.Hand, drawn...)
}

func (r *Room) refuse(seat Seat, reason string) {
	r.sendTo(seat, protocol.TypeError, protocol.ErrorPayload{Reason: reason})
}

func (r *Room) sendTo(seat Seat, t protocol.Type, payload any) {
	c, ok := r.clients[seat]
	if !ok {
		return
	}
	if err := c.WriteMessage(t, payload); err != nil {
		r.log.Warn("ecriture impossible", "seat", int(seat), "err", err)
	}
}

// broadcastState envoie a chaque joueur sa propre vue : les deux messages
// different, puisque chacun ne voit que sa main.
func (r *Room) broadcastState() {
	for seat := range r.clients {
		r.sendTo(seat, protocol.TypeState, r.state.ViewFor(seat))
	}
}
