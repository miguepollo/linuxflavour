# Continuar: medir la RAM con los recortes

Parado el 15 de diciembre de 2026, a petición, a mitad de montar el arnés. No hay ninguna medida nueva.

## Dónde estamos

- Última medida: 64,3 MiB (`results/phase1-idle-trim.txt`). Objetivo: 30 MiB.
- El commit va encima del PR #1 (6 de diciembre: kernel con `-Os`, sin LSM, netfilter ni compactación, `cgroup_disable`, `swiotlb=512`), que tampoco está medido. Al integrarlo se eligió `min_free_kbytes` 2048 en vez de 1024, y efifb vuelve al kernel (`FB=y`, `FB_EFI=y`) para que haya consola con los drivers gráficos bloqueados.
- En el repo hay dos rondas de recortes aplicadas y sin medir: sysctl de reservas (`min_free_kbytes` 2048, `watermark_scale_factor` 1, `lowmem_reserve_ratio`, `percpu_pagelist_high_fraction`), línea de comandos del kernel, opciones del kernel, módulos bloqueados, GPU y sonido bloqueados hasta los módulos `logind` y `audio`, servicios enmascarados y `noarp` en dhcpcd. El detalle y los costes de cada cambio están en `docs/measuring-ram.md` y `porhacerclaude`.
- Estimación con todo: unos 35 MiB, probablemente entre 33 y 38. La tabla está al final.
- El sample ahora guarda las listas por CPU, los hilos del kernel, las caches slab más grandes, quién usa vmalloc y los módulos con su tamaño. El informe lo imprime para el arranque mediano.

## Qué hay ya en `build/`

git lo ignora y ocupa unos 2,8 GB.

- `host/`: QEMU 11.1.4 y OVMF, bajados con `scripts/bootstrap-host-tools.py`.
- `debian-13.7.0-amd64-netinst.iso` (verificada), y `vmlinuz` e `initrd-preseed.gz` del instalador. `prepare-installer.sh` terminó.
- `src/linux-6.12.107`: código del kernel con la config ya generada (incluye el PR #1) y el bloqueo de opciones comprobado. La compilación se cortó a medias; como la config cambió con el PR #1, se recompilará casi todo.
- `debian-config/`: las configs de Debian de la medida anterior (genérica 6.12.107 y cloud 6.12.113), sacadas de snapshot.debian.org y verificadas por SHA1. Hay una copia en `boot/`.
- `tools/usr/bin/bc`: el host no tiene `bc` y el kernel lo necesita. Sale del paquete de Arch. `build-flavour-kernel.sh` ya mete `build/tools/usr/bin` en el PATH.
- `reference.qcow2`: instalación cortada, no sirve. `install-reference-vm.sh` lo vuelve a crear.

## Pasos

Todo desde la raíz del repo.

### 1. Compilar el kernel

Reaprovecha lo que ya está compilado.

```bash
bash scripts/build-flavour-kernel.sh
```

Necesita las configs en `build/boot`. `extract-boot.sh` borra esa carpeta, así que si faltan:

```bash
cp build/debian-config/config-* build/boot/
```

### 2. Instalar la VM

Tarda unos 15-20 minutos y baja los paquetes de deb.debian.org.

```bash
bash scripts/install-reference-vm.sh
```

### 3. Meter el kernel flavour en la VM

No hay script en el repo para esto. Este arranca la VM con el kernel genérico, `flavour.test` y `build/share` compartido por 9p, y dentro ejecuta `scripts/install-flavour-kernel.sh`, que instala el kernel y lo deja por defecto en GRUB. Es el mismo mecanismo que `measure-catalog.sh`, pero lee el UUID de la raíz del disco nuevo.

Guárdalo fuera del repo (por ejemplo `/tmp/install-kernel-in-vm.sh`) y ejecútalo con la ruta del repo:

```bash
bash /tmp/install-kernel-in-vm.sh "$PWD"
```

```bash
#!/bin/bash
set -euo pipefail

ROOT=$1
source "$ROOT/scripts/lib.sh"

bash "$ROOT/scripts/extract-boot.sh"
uuid=$(awk '$2 == "/" { sub(/^UUID=/, "", $1); print $1; exit }' "$BUILD/boot/fstab")
generic=$(ls "$BUILD"/boot/vmlinuz-*-amd64 | grep -v cloud | head -n 1)
ver=${generic##*/vmlinuz-}
[ -n "$uuid" ] && [ -f "$BUILD/boot/initrd.img-$ver" ] || { echo "boot files or root UUID missing" >&2; exit 1; }
[ -f "$BUILD/share/kernel/release" ] || { echo "flavour kernel is not staged" >&2; exit 1; }
echo "booting $ver with root UUID $uuid to install $(cat "$BUILD/share/kernel/release")"

cp "$ROOT/scripts/install-flavour-kernel.sh" "$BUILD/share/run-test.sh"
chmod 755 "$BUILD/share/run-test.sh"
rm -f "$BUILD/share/test-status.txt" "$BUILD/share/test-output.txt"

serial="$BUILD/kernel-install-serial.log"
qemu_common_args "$VARS" "$serial" measure
set +e
timeout 900 "$(qemu_system)" \
    "${QEMU_ARGS[@]}" \
    -kernel "$BUILD/boot/vmlinuz-$ver" \
    -initrd "$BUILD/boot/initrd.img-$ver" \
    -append "root=UUID=$uuid ro console=ttyS0,115200 flavour.test" \
    -fsdev "local,security_model=none,id=host,path=$BUILD/share" \
    -device virtio-9p-pci,fsdev=host,mount_tag=host
status=$?
set -e
echo "guest exit $status"
cat "$BUILD/share/test-output.txt" 2>/dev/null || true
[ "$(cat "$BUILD/share/test-status.txt" 2>/dev/null)" = "0" ] || { echo "kernel install failed" >&2; tail -n 40 "$serial" >&2; exit 1; }
echo "flavour kernel installed"
```

### 4. Medir

Cinco arranques, unos 10 minutos. `RESULT_PATH` evita pisar los resultados anteriores.

```bash
RESULT_PATH=results/phase1-reserves-trim.txt bash scripts/measure-headless.sh
```

### 5. Después de medir

- Comparar con 64,3 MiB y con la estimación de abajo.
- Usar las tablas nuevas del informe (listas por CPU, slab, vmalloc, módulos) para decidir la siguiente ronda de recortes.
- Anotar la medida en `planning-flavour.md`, `docs/measuring-ram.md` y `porhacerclaude`.

## Si se borra `build/`

- QEMU y OVMF: `python3 scripts/bootstrap-host-tools.py`.
- ISO e instalador: `bash scripts/prepare-installer.sh`.
- Kernel: `https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-6.12.107.tar.xz`, comprobado con `sha256sums.asc` del mismo directorio y descomprimido en `build/src/`.
- Config genérica: `https://snapshot.debian.org/file/7a6cd6a4c9dfa94a095548692e4acd0ef5ddc2fa` (`linux-config-6.12_6.12.107-1_amd64.deb`). Dentro, `usr/src/linux-config-6.12/config.amd64_none_amd64.xz`, descomprimido como `build/boot/config-6.12.107+deb13-amd64`.
- Config cloud: `https://snapshot.debian.org/file/8fcd8867e7f85d95f1600daba2d4cb868cb44561` (`linux-config-6.12_6.12.113-1_amd64.deb`). Dentro, `config.amd64_none_cloud-amd64.xz`, descomprimido como `build/boot/config-6.12.113+deb13-cloud-amd64`.
- `bc`: el paquete `bc` de Arch (repo core), extrayendo solo `usr/bin/bc` en `build/tools`.

## A tener en cuenta

- La ISO 13.7.0 ya no está en `current`. `vm/reference.env` apunta ahora a la ruta de archivo de Debian. El sistema instalado sale del espejo, así que será Debian 13.8: anotarlo junto a la medida.
- `extract-boot.sh` borra `build/boot`.
- `measure-catalog.sh` tiene el UUID y la versión del kernel de la instalación vieja. Fallará con la VM nueva hasta actualizarlos.
- Unos 1-1,5 MiB de la cifra son del propio canal de medida: el puerto virtio-serial reserva 64 colas y ~1 MiB de buffers en el guest. Idea pendiente: sacar la muestra por un segundo puerto serie, que no existe en una máquina real pero tampoco gasta.
- Si alguien activa THP en caliente, khugepaged sube `min_free_kbytes` a ~44 MiB por su cuenta y se pierde lo ganado en reservas.

## Estimación para comparar

Reconstruida sobre el arranque mediano de `phase1-idle-trim.txt` con la fórmula de `MemAvailable`.

| Parte | Antes (medido) | Después (estimado) |
|---|---|---|
| Reservas del kernel y términos de `MemAvailable` | 23,9 MiB | ~7,6 |
| vmalloc (módulos, pilas, framebuffer) | 11,5 | ~5,3 |
| Slab no recuperable | 11,4 | ~9,3 |
| Sin contador (listas por CPU, ftrace, hashes TCP, buffers) | 10,7 | ~6,4 |
| Memoria anónima de procesos | 5,5 | ~5,3 |
| Tablas de páginas y percpu | 1,2 | ~1,1 |
| **Total** | **64,3** | **~35** |

La fila más incierta es "sin contador": no se sabe cuánto había en las listas por CPU (de 0 a ~6 MiB). La estimación no incluye el PR #1, así que con él debería salir algo menos.
