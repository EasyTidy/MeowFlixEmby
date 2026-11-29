#!/bin/sh
# Post-install hint. The systemd unit is a per-user unit, so it cannot be
# enabled for every user from here.
echo ""
echo "MeowFlixEmby installed: /usr/bin/meowflix"
echo ""
echo "To run it at login (as your own user, not root):"
echo "  mkdir -p ~/.config/meowflix"
echo "  cp /usr/share/doc/meowflix/meowflix.example.yaml ~/.config/meowflix/meowflix.yaml"
echo "  \${EDITOR:-nano} ~/.config/meowflix/meowflix.yaml"
echo "  systemctl --user daemon-reload"
echo "  systemctl --user enable --now meowflix.service"
echo ""
exit 0
