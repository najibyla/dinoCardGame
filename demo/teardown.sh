#!/usr/bin/env bash
# Arrete tout ce que setup.sh a lance.
tmux kill-session -t demo 2>/dev/null || true
pkill -f 'bin/server' 2>/dev/null || true
exit 0
