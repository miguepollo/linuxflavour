# TUI

The catalogue browser is a single Go binary. Run it yourself; nothing starts it at boot.

```sh
flavour
```

`flavour tui` is the same screen. Text is English.

The screen names where you are, describes the highlighted row, and lists only the keys that do something there.

## Navigation

- Arrow keys move. Enter opens the highlighted row.
- Categories open modules. A module is either one service or a group of apps.
- Apps inside a module are ordered from the lowest RAM figure to the highest. Apps that have not been measured yet are listed after the ones with a figure, by name.
- A figure shown as "about N MiB" is a typical idle size, used so the row has a place in that order. Press t after installing to replace it with a measurement.
- A service row shows `off`, `on`, or `installed outside flavour`.
- Esc goes back. q quits.

## Detail

The detail screen shows the description, whether it is installed, memory, installed size, and dependencies.

- `on` or `installed` means this tool installed it.
- `installed outside flavour` means apt installed it outside the tool. It can still be removed from here.
- `off` or `not installed` means it is not on the system.

Press i to install. Press u to remove. On an app, press t to launch it and measure its memory.

## Network

Network is part of the base. It stays on, and install and uninstall do nothing to it. Open System, then Network.

- The first screen lists interfaces it found. A wi-fi interface shows its address and network name when it is already connected. `iwd` requests that address. Ethernet shows the cable and the address. `dhcpcd` requests it.
- Enter on a wi-fi interface scans for networks.
- Enter on an open network connects immediately.
- Enter on a protected network asks for the password. Enter connects. Esc cancels. Ctrl+T shows the password.
- A network marked `8021x` asks for a username, then a password.
- r scans or refreshes again. d disconnects wi-fi. Ethernet disconnects when the cable is unplugged.

iwd stores the password so the machine can reconnect. The flavour state file does not.

Wi-Fi setup needs `iwd` and `iwctl`. The base image enables both. D-Bus has to be running for iwd to answer; if the scan fails, the screen shows the error from `iwctl`.

## Desktops

Desktops is a catalogue category, not an install profile. Open it and install one session. The list runs from the smallest window manager to GNOME.

Installing a session also installs the pieces it needs. An X session installs X11, Logind, and D-Bus. A Wayland session installs Logind and D-Bus, and Foot when that is how it opens a terminal. Nothing in the category enables GDM, SDDM, or LightDM.

The page for each session gives the command. X sessions start from the tty with `startx` and that command. `startx` alone still follows root's `.xinitrc`, which starts xterm and twm. Wayland sessions, including Sway and KDE Plasma, start with their own command. Log in again first so the seat exists.

LXQt, LXDE, and Xfce show the reference-VM sample. The other rows say "about" until you measure them.

## Measuring an app

t, on an app, launches it in the current graphical session, waits 12 seconds, and stores how much RAM its processes use. The list is reordered with that number. This needs `DISPLAY` or a Wayland session. Install the app first.

To add an app, put it in the module file with a `command`. Then open it in the TUI and press t. No separate measurement run is required.

State is stored in `/var/lib/flavour/state.toml`.
