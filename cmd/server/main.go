// Commande server : le serveur multijoueur du jeu de cartes.
//
// Il fait autorite sur l'etat des parties. Le client LOVE 2D n'envoie que
// des intentions et affiche ce que le serveur lui renvoie ; aucune regle
// du jeu ne s'execute cote client.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/najibyla/dinoCardGame/internal/game"
	"github.com/najibyla/dinoCardGame/internal/hub"
	"github.com/najibyla/dinoCardGame/internal/transport"
)

func main() {
	addr := flag.String("addr", ":7777", "adresse d'ecoute TCP")
	deckPath := flag.String("deck", "decks/sample.json", "fichier JSON du paquet")
	handSize := flag.Int("hand", 5, "cartes distribuees a chaque joueur")
	debug := flag.Bool("debug", false, "journaux detailles")
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))

	// Ctrl+C et SIGTERM annulent le contexte, ce qui ferme l'ecouteur et
	// laisse les parties en cours se terminer proprement.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Le paquet est lu une seule fois au demarrage. Chaque partie en
	// recoit une copie melangee : un fichier illisible doit arreter le
	// serveur tout de suite, pas a la premiere partie.
	deckFile, err := os.Open(*deckPath)
	if err != nil {
		log.Error("paquet introuvable", "path", *deckPath, "err", err)
		os.Exit(1)
	}
	deck, err := game.LoadDeck(deckFile)
	_ = deckFile.Close()
	if err != nil {
		log.Error("paquet illisible", "path", *deckPath, "err", err)
		os.Exit(1)
	}
	log.Info("paquet charge", "path", *deckPath, "cards", deck.Len(), "hand", *handSize)

	h := hub.New(log, game.Rules{Deck: deck, HandSize: *handSize})
	srv := transport.NewServer(h, log)
	if err := srv.Listen(ctx, *addr); err != nil {
		// C'est l'erreur la plus frequente en developpement, et le message
		// brut de Go ne dit pas quoi faire.
		if errors.Is(err, syscall.EADDRINUSE) {
			log.Error("port deja utilise",
				"addr", *addr,
				"aide", "un serveur tourne deja : ss -lptn 'sport = "+*addr+"' puis kill <pid>, ou relancer avec -addr :7778")
			os.Exit(1)
		}
		log.Error("arret sur erreur", "err", err)
		os.Exit(1)
	}
	log.Info("arret propre")
}
