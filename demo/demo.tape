# Script VHS : enregistre une partie a deux joueurs en GIF.
#
#   go install github.com/charmbracelet/vhs@latest
#   pacman -S tmux ttyd
#   make demo
#
# La plomberie vit dans demo/setup.sh : VHS ne sait pas analyser des
# guillemets imbriques, et une bande sans plomberie se relit mieux.

Output demo/demo.gif

Set Shell       bash
Set FontSize    15
Set Width       1400
Set Height      400
Set Padding     18
Set Theme       "Catppuccin Mocha"
Set TypingSpeed 70ms
Set Framerate   24

# --- Mise en place, hors enregistrement.
Hide
Type './demo/setup.sh'
Enter
Sleep 4s
Type 'clear && tmux attach -t demo'
Enter
Sleep 2s
Show

# --- L'enregistrement commence ici. Alice est a gauche, bob a droite.
Sleep 3s

# Alice joue sa premiere carte : elle quitte sa main et apparait sur son
# plateau, chez elle comme chez bob.
Type 'jouer 1'
Sleep 1s
Enter
Sleep 3s

# Elle passe la main. L'ecran de bob passe au vert sans qu'il tape rien :
# c'est la goroutine de lecture reseau qui redessine.
Type 'passer'
Sleep 1s
Enter
Sleep 3s

# On bascule sur le volet de bob.
Ctrl+b
Type 'o'
Sleep 2s

Type 'jouer 2'
Sleep 1s
Enter
Sleep 3s

# Bob passe, puis tente de rejouer : le serveur refuse.
Type 'passer'
Enter
Sleep 2s
Type 'jouer 1'
Sleep 1s
Enter
Sleep 4s

# --- Nettoyage, hors enregistrement.
Hide
Type 'q'
Sleep 2s
Type './demo/teardown.sh'
Enter
Sleep 1s
Show
