# Modules

A module is a TOML file in `modules/`. The TUI and `flavour apply` / `flavour purge` read that directory.

```toml
id = "ssh"
name = "OpenSSH server"
description = "Remote login with sshd."
category = "system"
packages = ["openssh-server"]
units = ["ssh.service"]
system_users = ["sshd"]
depends = []
conflicts = []
ram_kib = 0
```

`flavour apply ssh` installs the packages with recommended packages disabled, unmasks and starts the units, and records the module in the state file. `flavour purge ssh` reverses that and deletes the system users listed in the file.

A module can also be a group of apps. The group itself is not installed. Each `[[apps]]` entry is installed on its own:

```toml
[[apps]]
id = "links"
name = "Links"
description = "Text-mode web browser."
packages = ["links"]
depends = []
command = "links"
ram_kib = 0
```

`command` is what `t` runs in a graphical session to measure the app. If you leave it out, the package name is used.

`ram_kib` in the TOML is a fallback. When `catalog/catalog.json` or `results/catalog.json` exists, or `FLAVOUR_CATALOG` points at a file, those measured numbers replace `ram_kib` and clear `ram_estimated`.

`ram_estimated = true` means the figure is a typical idle size used to order the list. The TUI shows it as "about N MiB". A measurement replaces it.

`deb_url` is an https `.deb` for a program Debian does not package. `packages` is still the dpkg name, used to detect it and to remove it. `prepare` lists Debian packages installed before that `.deb`, and removed with it.

Network is not a module. It is part of the base and cannot be disabled. The TUI connects ethernet and wi-fi from the System category.

Categories shipped for v1:

- system: ALSA, OpenSSH, time synchronization, D-Bus, Logind
- desktops: X11, and graphical sessions from dwm up to GNOME, lightest memory first
- browsers: Lynx, ELinks, Links, w3m, Dillo, NetSurf, Falkon, qutebrowser, Chromium, Epiphany, Firefox ESR
- communication: aerc, NeoMutt, irssi, WeeChat, Profanity, Claws Mail, Pidgin, Dino, nheko, Thunderbird, Evolution, Discord
- multimedia: cmus, MOC, feh, imv, mpv, Audacious, Qmmp, Parole, Celluloid, Quod Libet, VLC
- text: nano, joe, nnn, ranger, Midnight Commander, Vim, Neovim, micro, Emacs, st, Foot, Geany, Mousepad, Thunar, Kate

A desktop leaves the display manager off. X sessions start from the tty with `startx` and the command on the page. Wayland sessions start with that command after the next login, because Logind has to be running. GNOME installs `gnome-session` and `gnome-console`. Plasma installs `kde-plasma-desktop`. Budgie installs `budgie-core`. Those packages leave GDM, SDDM, and NetworkManager out of the dependency list.
