# Renders docs/demo/demo.gif with VHS (https://github.com/charmbracelet/vhs): `make demo VERSION=X.Y.Z`
# (VERSION is only the label shown in the TUI title).
# It runs ospaman inside a throwaway Linux container with a fake "demo" user, so the recording shows
# nothing from the machine it is made on. See docs/demo/run.sh and docs/demo/Dockerfile.
Require docker

Output docs/demo/demo.gif

Set Shell "bash"
Set FontSize 17
Set Width 1300
Set Height 700
Set Padding 16
Set Framerate 20
Set Theme "Catppuccin Mocha"
Set TypingSpeed 60ms

# Start the container off camera: pulling, starting and the trace take a few seconds.
Hide
Type "docker run -it --rm ospaman-demo"
Enter
Sleep 5s
Show

# 1. Every PATH entry, with the file and line that adds it, and what is wrong with it.
Sleep 3.5s
Type@600ms "jjjj"
Sleep 3s

# 2. Remove the duplicate, then the directories that no longer exist.
Type "D"
Sleep 2.5s
Type "x"
Sleep 3s

# 3. Preview exactly what will be written, then apply it with a backup.
Type "w"
Sleep 2.5s
Type@350ms "jjjjjj"
Sleep 2s
Enter
Sleep 3.5s

# 4. The backup that was just taken.
Type "4"
Sleep 3.5s
Type "1"
Sleep 2s
