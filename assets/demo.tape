# Render with: go build -o /tmp/lapsed . && vhs assets/demo.tape
Output assets/demo.gif

Set FontSize 18
Set Width 1240
Set Height 660
Set Padding 24
Set Theme "Catppuccin Mocha"

# Setup (hidden): put the built binary on PATH, work from the repo root.
Hide
Type "cd /Users/phry/Projects/lapsed && export PATH=/tmp:$PATH && clear"
Enter
Sleep 500ms
Show

Type "lapsed --crontab assets/demo.crontab --only cron"
Sleep 1s
Enter
Sleep 5s
