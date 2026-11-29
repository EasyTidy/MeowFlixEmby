MeowFlixEmby on macOS
=====================

Installed:
  /usr/local/bin/meowflix                               the program
  /usr/local/share/meowflix/meowflix.example.yaml       config template
  /usr/local/share/meowflix/com.easytidy.meowflix.plist LaunchAgent template
  /usr/local/share/meowflix/README.md, CHANGELOG.md

1. Create your config:
     mkdir -p ~/Library/Application\ Support/meowflix
     cp /usr/local/share/meowflix/meowflix.example.yaml \
        ~/Library/Application\ Support/meowflix/meowflix.yaml
   Edit server.address / username / password and players.exe.

2. Run in the foreground:
     meowflix -config ~/Library/Application\ Support/meowflix/meowflix.yaml

3. Run at login (optional, per user):
     cp /usr/local/share/meowflix/com.easytidy.meowflix.plist ~/Library/LaunchAgents/
     # replace YOURNAME in the copied file with your user name
     launchctl load ~/Library/LaunchAgents/com.easytidy.meowflix.plist

Uninstall:
     launchctl unload ~/Library/LaunchAgents/com.easytidy.meowflix.plist 2>/dev/null
     rm -f ~/Library/LaunchAgents/com.easytidy.meowflix.plist
     sudo rm -f /usr/local/bin/meowflix
     sudo rm -rf /usr/local/share/meowflix
     sudo pkgutil --forget com.easytidy.meowflix
