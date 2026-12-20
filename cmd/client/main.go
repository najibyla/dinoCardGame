// Commande client : un client en mode texte pour le serveur de jeu.
//
// Il sert a deux choses. D'abord a jouer sans attendre que le client
// LOVE 2D sache parler au reseau. Ensuite a eprouver le serveur : il
// affiche exactement ce que le serveur envoie, ni plus, ni moins — ce qui
// rend visible, par exemple, le fait que la main de l'adversaire n'arrive
// jamais.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/najibyla/dinoCardGame/internal/protocol"
	"github.com/najibyla/dinoCardGame/internal/transport"
)

// Codes ANSI, ecrits a la main : ajouter une bibliotheque d'affichage pour
// six sequences d'echappement couterait plus qu'elle ne rapporte, et le
// module n'a aujourd'hui aucune dependance externe.
const (
	reset  = "\033[0m"
	bold   = "\033[1m"
	dim    = "\033[2m"
	green  = "\033[32m"
	yellow = "\033[33m"
	red    = "\033[31m"
	cyan   = "\033[36m"
	// 2J efface l'ecran visible, 3J vide l'historique de defilement. Sans
	// 3J, les redessins successifs s'empilent et des fragments de l'image
	// precedente restent visibles en remontant — genant a l'usage, et
	// surtout a l'enregistrement d'une demonstration.
	clear = "\033[H\033[2J\033[3J"
)

// ui garde la derniere vue recue. Le mutex protege contre l'entrelacement
// de la goroutine de lecture reseau et de celle du clavier, qui toutes
// deux veulent ecrire a l'ecran.
type ui struct {
	mu     sync.Mutex
	state  *protocol.StateView
	room   string
	seat   int
	notice string
}

func main() {
	addr := flag.String("addr", "127.0.0.1:7777", "adresse du serveur")
	name := flag.String("name", "", "votre nom")
	room := flag.String("room", "", "code du salon ; vide pour en creer un")
	flag.Parse()

	if *name == "" {
		*name = fmt.Sprintf("joueur-%d", os.Getpid()%1000)
	}

	raw, err := net.Dial("tcp", *addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%sconnexion impossible a %s : %v%s\n", red, *addr, err, reset)
		fmt.Fprintf(os.Stderr, "le serveur tourne-t-il ? ./bin/server -addr %s\n", *addr)
		os.Exit(1)
	}
	conn := transport.New(raw)
	defer conn.Close()

	u := &ui{}
	if err := conn.WriteMessage(protocol.TypeJoin, protocol.JoinPayload{Name: *name, Room: *room}); err != nil {
		fmt.Fprintf(os.Stderr, "%senvoi du join impossible : %v%s\n", red, err, reset)
		os.Exit(1)
	}

	// La lecture reseau tourne a part : sans cela, un joueur qui reflechit
	// devant son clavier n'afficherait pas les coups de son adversaire.
	done := make(chan struct{})
	go u.readLoop(conn, done)

	u.inputLoop(conn, done)
}

// readLoop consomme les messages du serveur jusqu'a la deconnexion.
func (u *ui) readLoop(conn *transport.Conn, done chan struct{}) {
	defer close(done)
	for {
		env, err := conn.Read()
		if err != nil {
			u.mu.Lock()
			u.notice = red + "connexion au serveur perdue" + reset
			u.mu.Unlock()
			u.render()
			return
		}
		switch env.Type {
		case protocol.TypeJoined:
			p, err := protocol.DecodePayload[protocol.JoinedPayload](env)
			if err != nil {
				continue
			}
			u.mu.Lock()
			u.room, u.seat = p.Room, p.Seat
			u.notice = green + "salon " + p.Room + " — vous etes le joueur " + strconv.Itoa(p.Seat) + reset
			u.mu.Unlock()

		case protocol.TypeState:
			st, err := protocol.DecodePayload[protocol.StateView](env)
			if err != nil {
				continue
			}
			u.mu.Lock()
			u.state = &st
			u.mu.Unlock()

		case protocol.TypeError:
			p, _ := protocol.DecodePayload[protocol.ErrorPayload](env)
			u.mu.Lock()
			u.notice = red + "refuse : " + humanReason(p.Reason) + reset
			u.mu.Unlock()

		case protocol.TypePong:
			u.mu.Lock()
			u.notice = dim + "pong" + reset
			u.mu.Unlock()
		}
		u.render()
	}
}

// inputLoop lit les commandes au clavier.
func (u *ui) inputLoop(conn *transport.Conn, done chan struct{}) {
	scanner := bufio.NewScanner(os.Stdin)
	for {
		select {
		case <-done:
			return
		default:
		}
		if !scanner.Scan() {
			return
		}
		fields := strings.Fields(strings.ToLower(strings.TrimSpace(scanner.Text())))
		if len(fields) == 0 {
			u.render()
			continue
		}

		switch fields[0] {
		case "q", "quit", "quitter":
			return

		case "p", "passer", "end":
			_ = conn.WriteMessage(protocol.TypeEndTurn, nil)

		case "ping":
			_ = conn.WriteMessage(protocol.TypePing, nil)

		case "j", "jouer", "play":
			if len(fields) < 2 {
				u.setNotice(yellow + "usage : jouer <numero>" + reset)
				continue
			}
			n, err := strconv.Atoi(fields[1])
			if err != nil {
				u.setNotice(yellow + "numero de carte invalide" + reset)
				continue
			}
			card, ok := u.cardAt(n)
			if !ok {
				u.setNotice(yellow + "aucune carte a ce numero" + reset)
				continue
			}
			_ = conn.WriteMessage(protocol.TypePlayCard, protocol.PlayCardPayload{
				CardID: card.ID,
				Zone:   "attack",
			})

		default:
			u.setNotice(yellow + "commandes : jouer <n> | passer | ping | quitter" + reset)
		}
	}
}

// cardAt traduit le numero affiche en identifiant de carte. Le joueur voit
// 1, 2, 3 ; le serveur n'accepte que des identifiants d'exemplaire.
func (u *ui) cardAt(n int) (protocol.Card, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state == nil {
		return protocol.Card{}, false
	}
	for _, p := range u.state.Players {
		if p.Seat == u.seat && p.Hand != nil {
			hand := *p.Hand
			if n < 1 || n > len(hand) {
				return protocol.Card{}, false
			}
			return hand[n-1], true
		}
	}
	return protocol.Card{}, false
}

func (u *ui) setNotice(msg string) {
	u.mu.Lock()
	u.notice = msg
	u.mu.Unlock()
	u.render()
}

// render redessine tout l'ecran. Reecrire entierement plutot que corriger
// des lignes evite de gerer un curseur, et reste fluide a cette taille.
func (u *ui) render() {
	u.mu.Lock()
	defer u.mu.Unlock()

	var b strings.Builder
	b.WriteString(clear)

	st := u.state
	if st == nil {
		b.WriteString(bold + "  dinoCardGame — client terminal" + reset + "\n\n")
		if u.notice != "" {
			b.WriteString("  " + u.notice + "\n")
		}
		b.WriteString(dim + "  en attente du serveur...\n" + reset)
		fmt.Print(b.String())
		return
	}

	// En-tete : salon, phase, et a qui est le tour.
	turnLabel := yellow + "tour de l'adversaire" + reset
	if st.Turn == st.You {
		turnLabel = green + bold + "VOTRE TOUR" + reset
	}
	if st.Phase != "playing" {
		turnLabel = dim + "phase : " + st.Phase + reset
	}
	fmt.Fprintf(&b, "  %sSalon %s%s   %s\n", bold, st.Room, reset, turnLabel)
	b.WriteString("  " + strings.Repeat("─", 58) + "\n")

	// L'adversaire d'abord : on ne connait que la taille de sa main, et
	// c'est precisement ce que ce client doit rendre visible.
	for _, p := range st.Players {
		if p.Seat == st.You {
			continue
		}
		statut := green + "connecte" + reset
		if !p.Connected {
			statut = red + "deconnecte" + reset
		}
		fmt.Fprintf(&b, "  %-12s %s   main : %s%d cartes, contenu inconnu%s\n",
			p.Name, statut, dim, p.HandSize, reset)
		fmt.Fprintf(&b, "  %splateau : %s%s\n", dim, boardLine(p.Board), reset)
	}
	b.WriteString("  " + strings.Repeat("─", 58) + "\n")

	// Puis soi-meme, avec la main detaillee et numerotee.
	for _, p := range st.Players {
		if p.Seat != st.You {
			continue
		}
		fmt.Fprintf(&b, "  %s%s (vous)%s\n", cyan, p.Name, reset)
		fmt.Fprintf(&b, "  %splateau : %s%s\n\n", dim, boardLine(p.Board), reset)
		if p.Hand == nil || len(*p.Hand) == 0 {
			b.WriteString(dim + "  main vide\n" + reset)
			break
		}
		for i, c := range *p.Hand {
			fmt.Fprintf(&b, "   %s[%d]%s %-18s force %d%s\n",
				bold, i+1, reset, c.Name, c.Strength, costLine(c))
		}
	}

	b.WriteString("\n  " + strings.Repeat("─", 58) + "\n")
	if u.notice != "" {
		b.WriteString("  " + u.notice + "\n")
	}
	b.WriteString(dim + "  jouer <n>   passer   ping   quitter" + reset + "\n> ")
	fmt.Print(b.String())
}

func boardLine(cards []protocol.Card) string {
	if len(cards) == 0 {
		return "—"
	}
	names := make([]string, 0, len(cards))
	for _, c := range cards {
		names = append(names, c.Name)
	}
	return strings.Join(names, ", ")
}

func costLine(c protocol.Card) string {
	switch {
	case c.CostAmi > 0:
		return fmt.Sprintf("   ami %d", c.CostAmi)
	case c.CostFood > 0:
		return fmt.Sprintf("   nourriture %d", c.CostFood)
	default:
		return ""
	}
}

// humanReason traduit les motifs du serveur. Le serveur envoie des codes
// stables, lisibles par une machine ; la mise en forme appartient au
// client, et c'est ce qui permet de le traduire sans toucher au serveur.
func humanReason(reason string) string {
	switch reason {
	case "not_your_turn":
		return "ce n'est pas votre tour"
	case "card_not_in_hand":
		return "cette carte n'est pas dans votre main"
	case "room_full":
		return "le salon est complet"
	case "room_not_found":
		return "salon introuvable"
	case "unsupported_message":
		return "message non supporte"
	case "malformed_payload":
		return "message mal forme"
	case "server_busy":
		return "serveur sature, reessayez"
	case "join_required":
		return "il faut rejoindre un salon d'abord"
	default:
		return reason
	}
}
