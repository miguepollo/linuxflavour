# Measuring RAM

The official figure is `MemTotal - MemAvailable` from `/proc/meminfo`, read on the installed reference virtual machine. It includes kernel memory. There is no swap and no zram.

## Idle system

`scripts/measure-headless.sh` boots the reference VM five times. Each boot waits 60 seconds and records the figure. The published value is the median. The process table is diagnostic only.

```sh
bash scripts/measure-headless.sh
```

Results are written to `results/phase1-headless.txt`.

## Applications

`scripts/measure-catalog.sh` installs each catalogue package, opens it, waits 12 seconds, and subtracts the memory used just before launch. Page cache is dropped before that baseline. The package is then purged. The run is repeated. The catalogue stores the median of the two runs.

Text programs run in a terminal with `TERM` set. Graphical programs run as the user `flavour` on `DISPLAY=:99`, an Xorg dummy screen with twm. When the system-wide delta is swallowed by other memory moving around, the catalogue stores the sum of that program's PSS instead, and says so in `method`.

```sh
bash scripts/measure-catalog.sh
```

The JSON catalogue is `catalog/catalog.json`. Fields: package, version, RAM, both runs, launch command, method, date, Debian version, and the virtual machine description.

The TUI orders apps with these numbers.
