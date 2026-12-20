#!/usr/bin/env bash
# Prepare la scene de l'enregistrement : un serveur, et deux clients cote
# a cote dans tmux. Ce script existe parce que le parseur de VHS n'accepte
# pas de guillemets imbriques dans une commande Type — et parce qu'une
# bande sans plomberie se relit beaucoup mieux.
set -euo pipefail
cd "$(dirname "$0")/.."

PORT=${PORT:-7790}
LOG=/tmp/vhs-server.log

# On repart d'une scene propre : un serveur ou une session oublies
# feraient echouer l'enregistrement de facon deroutante.
pkill -f 'bin/server' 2>/dev/null || true
tmux kill-session -t demo 2>/dev/null || true
rm -f "$LOG"

./bin/server -addr ":$PORT" -deck decks/sample.json -hand 5 > "$LOG" 2>&1 &

# Attendre que le serveur ecoute vraiment, plutot que de dormir une duree
# arbitraire qui serait trop courte un jour de charge.
for _ in $(seq 1 60); do
    if (exec 3<>"/dev/tcp/127.0.0.1/$PORT") 2>/dev/null; then exec 3>&-; break; fi
    sleep 0.2
done

# 164 colonnes : chaque volet en recoit 81, assez pour que les lignes du
# client ne se coupent pas. 17 lignes : la hauteur exacte du contenu, pour
# ne pas enregistrer du vide.
tmux new-session -d -s demo -x 164 -y 17

# La barre d'etat afficherait le nom de la machine et le chemin courant
# dans un GIF destine a etre publie.
tmux set -t demo -g status off
tmux send-keys -t demo "./bin/client -addr 127.0.0.1:$PORT -name alice" Enter

# Le code du salon n'existe qu'une fois alice connectee ; on le lit dans
# le journal du serveur pour que bob rejoigne la meme partie.
ROOM=""
for _ in $(seq 1 60); do
    ROOM=$(grep -oP 'room=\K[A-Z0-9]{4}' "$LOG" 2>/dev/null | head -1 || true)
    [ -n "$ROOM" ] && break
    sleep 0.2
done
if [ -z "$ROOM" ]; then
    echo "aucun salon cree : le serveur a-t-il demarre ?" >&2
    exit 1
fi

tmux split-window -h -t demo
tmux send-keys -t demo "./bin/client -addr 127.0.0.1:$PORT -name bob -room $ROOM" Enter
tmux select-pane -t demo.0   # le curseur revient chez alice, qui joue en premier
sleep 1
