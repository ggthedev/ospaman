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

# Pacing: each screen stays long enough to read, and no longer. The frame rate (Set Framerate) only
# changes smoothness, not speed; the speed comes from the Sleep and Type@ values below.

# 1. Every PATH entry, with the file and line that adds it, and what is wrong with it.
Sleep 2.5s
Type@350ms "jjjj"
Sleep 1.8s

# 2. Remove the duplicate, then the directories that no longer exist.
Type "D"
Sleep 1.4s
Type "x"
Sleep 1.6s

# 3. Preview exactly what will be written, then apply it with a backup.
Type "w"
Sleep 1.4s
Type@150ms "jjjjjj"
Sleep 1.2s
Enter
Sleep 2s

# 4. The backup that was just taken.
Type "4"
Sleep 2s
Type "1"
Sleep 1.2s
