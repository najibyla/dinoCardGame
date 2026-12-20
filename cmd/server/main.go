// Commande server : le serveur multijoueur de the card game.
//
// Il fait autorite sur l'etat des parties. Le client LOVE 2D n'envoie que
// des intentions et affiche ce que le serveur lui renvoie ; aucune regle
// du jeu ne s'execute cote client.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/najibyla/dinoCardGame/internal/hub"
	"github.com/najibyla/dinoCardGame/internal/transport"
)

func main() {
	addr := flag.String("addr", ":7777", "adresse d'ecoute TCP")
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

	srv := transport.NewServer(hub.New(log), log)
	if err := srv.Listen(ctx, *addr); err != nil {
		log.Error("arret sur erreur", "err", err)
		os.Exit(1)
	}
	log.Info("arret propre")
}
