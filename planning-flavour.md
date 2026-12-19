# Planning: flavour de Linux minimalista (v1)

## Contexto y objetivo

Flavour de uso general, basado en Debian stable, solo x86_64. Busca la mínima RAM posible en reposo. Salvo la red, todo viene apagado y el usuario enciende servicios y aplicaciones desde un TUI. El proyecto se publicará como open source.

La v1 incluye la base medida, el sistema de módulos, el TUI, el catálogo de RAM, el instalador y los cuatro perfiles.

## Decisiones cerradas

- **Base:** Debian 13 (trixie), la stable actual. El catálogo y la ISO se fijan a una point release concreta (hoy 13.7) y se regeneran con cada point release.
- **Arquitectura:** solo x86_64.
- **Uso:** general. No se optimiza para un solo tipo de máquina.
- **apt:** `Install-Recommends=false` en todo el sistema.
- **Init:** systemd. Queda fuera de la v1 cambiar de init: los módulos se definen como unidades systemd.
- **Red:** parte de la base, encendida siempre, no se pregunta en la instalación. Ethernet con dhcpcd. El wifi lo asocia y lo configura iwd, DHCP incluido. systemd-networkd queda enmascarado.
- **udev:** enumera el hardware presente al arrancar y luego se para. Un dispositivo enchufado después no se configura hasta que se vuelva a arrancar udev.
- **Kernel:** el que menos RAM ocupe en reposo. En la fase 1 se compara `linux-image-amd64` con un kernel reducido. El reducido solo se adopta si mide menos y arranca la VM de referencia y el hardware real de la fase 6, wifi incluido. El reducido parte de la config cloud, con `NR_CPUS=32`, sin NUMA, sin memory hotplug y sin la syscall de BPF. El intérprete BPF clásico se queda porque lo selecciona la red. Las máquinas con más de 32 hilos arrancan con 32 CPUs. También va con `-Os`, con el unwinder por adivinación (sin tablas ORC ni frame pointers), sin hugepages transparentes, sin compactación, sin KSM, sin KFENCE, sin PSI, sin ftrace ni kprobes, con tick idle (no nohz full) y sin los controladores de cgroup que la base no usa. debugfs no se compila. NVMe, FUSE y virtio-fs son módulos. El framebuffer y efifb van dentro, para que haya consola con los drivers gráficos bloqueados. Tampoco entran netfilter, el planificador de colas, IPsec, io_uring, DAX ni los drivers de IOMMU. Xen, la hibernación, la emulación de 32 bits, kexec, IMA y los LSM (AppArmor incluido) quedan fuera de la imagen. Suspend, el guest de KVM, EFI, wifi, USB y los gráficos se quedan. Perf no se puede quitar: x86 lo selecciona. El intérprete BPF clásico se queda porque lo selecciona la red. La línea de arranque apaga hugepages, PSI, el watchdog NMI, debugfs y audit, limita SWIOTLB a 1 MiB, reduce las tablas hash de TCP y UDP y desactiva esos controladores. La marca de agua mínima queda en 2 MiB (`vm.min_free_kbytes=2048`, `vm.watermark_scale_factor=1`), sin reserva en `ZONE_DMA` y con las listas libres por CPU al mínimo. Los drivers de GPU y sonido no cargan hasta activar los módulos `logind` y `audio`.
- **journald:** `Storage=volatile` y `RuntimeMaxUse` bajo (tope inicial 16M, a confirmar con la medición).
- **Servicios opcionales de la base:** sshd, systemd-timesyncd y dbus vienen apagados. El instalador pregunta si se activan. La respuesta por defecto es no. Después se pueden cambiar desde el TUI.
- **Audio:** módulo, apagado por defecto, se puede quitar por completo. Implementación de la v1: ALSA. PipeWire queda fuera de la v1 porque arrastra una sesión y dbus, y dbus va apagado por defecto.
- **Consola:** login por tty. El TUI va instalado y lo lanza el usuario; no arranca solo.
- **Idioma del TUI y de la documentación publicada:** inglés. Otros idiomas quedan fuera de la v1.
- **Módulos del TUI:** paquetes de Debian. Discord no está en Debian: el TUI baja el `.deb` oficial. Flatpak, AppImage y compilados a mano los instala el usuario fuera del TUI y, si no están en el catálogo, no aparecen.
- **Formato:** módulos y estado en TOML. Catálogo de mediciones en JSON.
- **Estado:** fichero `/var/lib/flavour/state.toml` (la ruta cambia cuando el proyecto tenga nombre). Al arrancar, el TUI compara ese fichero con apt. Si un paquete del catálogo está instalado y no lo instaló el TUI, lo muestra como instalado con origen externo. Se puede desinstalar desde el TUI.
- **ISO:** lleva solo los paquetes de la base (kernel, red, apt, firmware y el TUI). El resto se instala después, por la red, desde el espejo de Debian. `scripts/build-iso.sh` genera `build/flavour-13.7.0-amd64.iso` para VirtualBox: arranca sola, usa el primer disco (sda o vda) y deja el sistema encendido, con el gestor de ventanas mínimo para medir apps. La contraseña de esa ISO es `flavour`. La imagen de medición de QEMU sigue apagándose tras la muestra.
- **Firmware:** la ISO incluye `non-free-firmware`. Sin eso el wifi de la fase 6 no llega a enlazar y no se pueden instalar más paquetes. El código propio del proyecto sigue siendo libre; el firmware es el de Debian y se documenta como tal.
- **Medición oficial:** `MemTotal - MemAvailable` de `/proc/meminfo`, leído en el sistema ya instalado. Incluye la memoria del kernel. Sin swap y sin zram. Se espera 60 segundos a que el sistema se asiente, se repite al menos 5 veces y se publica la mediana. El desglose por proceso (PSS) se guarda solo para diagnosticar.
- **Cifras de aplicaciones:** suma de la RAM del sistema al abrir la app y llegar a su estado inicial, con el mismo método. Dentro de cada módulo, las apps se listan de menor a mayor RAM medida.

### Perfiles de instalación

Elegibles durante la instalación. GNOME y KDE Plasma no son perfiles: no entran en el estándar de poca RAM. El TUI sí los instala después, con el resto de sesiones gráficas, ordenadas de menor a mayor RAM. Ninguna arranca un display manager.

1. **Headless.** Sin pila gráfica.
2. **Gestor de ventanas mínimo.** X11, sin display manager, sesión lanzada desde la tty. El gestor es el paquete de Debian que mida menos en reposo y pueda abrir una terminal. Candidatos iniciales a medir: twm, dwm y jwm. Wayland no entra en este perfil.
3. **Entorno ligero.** El gestor mínimo más barra, gestor de ficheros y terminal, todos paquetes de Debian. No es un entorno de escritorio empaquetado.
4. **Entorno completo.** El más ligero entre LXDE, LXQt y Xfce, elegido por la medición en la VM de referencia.

Ningún perfil arranca un display manager. La sesión gráfica sale de la tty.

### Objetivos de RAM (provisionales, a validar en la fase 1)

Medidos con la fórmula oficial, servicios opcionales apagados, sin audio:

- Headless con red: por debajo de unos 30 MB en reposo.
- Gestor de ventanas mínimo: por debajo de unos 100 MB en reposo.
- Entorno ligero y entorno completo: se fijan con los datos medidos. No se inventan cifras antes.

Medición headless del 19 de octubre de 2026: mediana 66.4 MiB con el kernel `6.12.107-flavour` (cinco arranques). Ese kernel partía de la config cloud de Debian, con `NR_CPUS=64`, sin memory cgroup, y con wifi, USB y DRM como módulos. El kernel genérico de Debian, ya con journald enmascarado, medía 75.4 MiB. Antes de recortar la base eran 159.1 MiB. Unos 19 MiB eran procesos y el resto el kernel. iwd está habilitado y no queda en marcha: la VM no tiene wifi.

Medición headless del 30 de octubre de 2026: mediana 64.3 MiB (cinco arranques, de 63.2 a 66.2). udev enumera el hardware y se para. Ethernet usa dhcpcd; iwd configura el wifi. El kernel `6.12.107-flavour` se rehízo con `NR_CPUS=32`, sin NUMA, sin memory hotplug y sin la syscall de BPF. El userspace queda en 17.2 MiB. dhcpcd son cuatro procesos, por la separación de privilegios, y suman unos 5 MiB de PSS, parecido a networkd. Percpu en esta VM de 2 CPUs es 0.5 MiB, así que el tope de CPUs, NUMA y el hotplug no mueven la métrica. El objetivo de 30 MiB sigue sin cumplirse. El wifi real sigue sin probarse.

Medición headless del 16 de diciembre de 2026: mediana 28.5 MiB (cinco arranques, de 28.5 a 28.9). Se cumple el objetivo de 30 MiB. Incluye el PR #1 (kernel con `-Os`, sin LSM ni netfilter, `cgroup_disable`, `swiotlb=512`) y las dos rondas de recortes de `docs/measuring-ram.md`. Unos 16 MiB de la bajada son reservas del kernel (de 23.9 a 7.9 MiB): no es memoria que estuviera en uso, sino memoria que el kernel ya no aparta y que queda para los programas. El resto: vmalloc de 11.5 a 2.3 MiB (de 58 a 35 módulos, sin el framebuffer de bochs), slab no recuperable de 11.4 a 7.7 y memoria del kernel sin contador de 10.7 a 4.0. El userspace sigue en 17.4 MiB. La VM se reinstaló: base-files 13.7 y kernels de Debian 6.12.122 del espejo, aunque se mide el kernel flavour.

Catálogo de apps (19 de octubre de 2026), mediana de dos corridas, ya usado por el TUI para ordenar: Links 3.6 MiB, Midnight Commander 5.5, Vim 8.1, w3m 9.9, NeoMutt 11.8, Chromium 126, Falkon 158, mpv 160. Las de texto y mpv son la suma PSS de sus procesos; Chromium y Falkon son el aumento de `MemTotal - MemAvailable`. Falkon quedó en 178 y 139 MiB, dentro del margen del 25 %.

Entornos, una muestra a los 30 s con el servidor X dummy: LXQt 119 MiB, LXDE 147, Xfce 184. El perfil completo queda en LXQt.

### VM de referencia

Siempre la misma, para que las cifras se puedan comparar:

- x86_64, sistema instalado desde la ISO (no se mide la sesión live).
- 2 vCPU, 2048 MB de RAM sin ballooning, disco de 20 GB con virtio.
- UEFI, sin swap y sin zram.
- Red por virtio, con la pila de la base.

### Instalador

Debian Installer. El particionado sigue siendo interactivo; el preseed solo fija el perfil, `Install-Recommends=false`, la red y los servicios apagados por defecto.

- BIOS y UEFI.
- Disco completo o particionado manual.
- Dual boot: conserva otros sistemas y las entradas EFI existentes.
- Cifrado de disco opcional (LUKS).

### TUI

- Lo lanza el usuario. Textos en inglés. Binario único en Go.
- Navegación: categoría, módulo y, dentro del módulo, apps ordenadas de menor a mayor RAM.
- Un módulo es un servicio (audio, ssh, tiempos, dbus) o un grupo de apps. Instalar y quitar actúa sobre el servicio o sobre cada app.
- Cada ficha muestra descripción, RAM medida, tamaño en disco, dependencias y origen (TUI o externo).
- La red se muestra como base, encendida y no desactivable. Desde el TUI se detectan interfaces, se elige una red wifi, se escribe la contraseña y se conecta. Ethernet muestra el cable y la dirección.

### Catálogo de la v1

Categorías iniciales:

- **Sistema:** audio (ALSA), sshd, systemd-timesyncd, dbus y logind. La red es base, no un módulo desactivable. Logind sigue enmascarado hasta que una sesión gráfica lo enciende.
- **Escritorios:** sesiones gráficas de Debian, de menor a mayor RAM. X11 es un módulo aparte. GNOME no instala GDM y Plasma no instala SDDM.
- **Navegadores:** como mínimo Falkon y Chromium, para tener un extremo ligero y uno pesado.
- **Comunicación.**
- **Multimedia.**
- **Texto y ficheros.**

Los paquetes concretos de comunicación, multimedia y texto se eligen al construir el catálogo, solo desde Debian, y entran ordenados por la RAM medida. Más categorías quedan fuera de la v1.

## Preguntas abiertas

- **Nombre del proyecto y licencia.** La ruta del estado y el nombre del binario dependen del nombre.

## Fase 1: base y medición de referencia

Objetivo: comprobar que los objetivos de RAM son alcanzables antes de construir encima.

1. Documentar la VM de referencia con la configuración de arriba e instalar en ella Debian 13 desde la imagen de la v1.
2. Construir esa imagen con Debian Installer y un conjunto local de paquetes mínimo: kernel, red (dhcpcd e iwd), apt, `non-free-firmware` y lo imprescindible para llegar a una tty. `Install-Recommends=false`. sshd, timesyncd, dbus y audio apagados. journald en volátil. udev se para tras enumerar el hardware.
3. Medir en el sistema instalado, no en el live. Esperar 60 segundos y registrar `MemTotal - MemAvailable`. Repetir al menos 5 veces y publicar la mediana. Guardar también el PSS por proceso para ver qué se puede quitar.
4. Repetir la medición headless con `linux-image-amd64` y con el kernel reducido. Quedarse con el que menos use si el reducido arranca.
5. Medir los candidatos a gestor mínimo (twm, dwm, jwm) en la misma VM, sesión desde la tty, y dejar el de menor mediana.

**Criterio de salida:** cifras del headless y del gestor mínimo comparadas con 30 MB y 100 MB. Si no se alcanzan, ajustar el objetivo con los datos. Decisión de kernel anotada.

## Fase 2: sistema de módulos

1. Definir el TOML de módulo: id, nombre, categoría, paquetes de Debian, unidades systemd, configuración, dependencias, conflictos y RAM medida.
2. Activar y desactivar: instalar con apt en modo no interactivo, habilitar o deshabilitar unidades, aplicar la configuración y purgar sin restos (paquetes, unidades, ficheros de configuración del módulo y usuarios de sistema que el módulo haya creado).
3. Resolver dependencias y avisar de conflictos antes de aplicar.
4. Módulos de sistema de la v1: audio ALSA (instalable y purgable del todo), sshd, systemd-timesyncd y dbus. La red no es un módulo desactivable.

**Criterio de salida:** activar y purgar audio, ssh, timesync y dbus no deja restos. Con los cuatro apagados, la medición headless no sube respecto a la fase 1.

## Fase 3: TUI en Go

1. Categorías, módulos y apps. Dentro de cada módulo, las apps van de menor a mayor RAM medida.
2. Ficha con descripción, RAM, tamaño en disco, dependencias y origen.
3. Acciones: instalar y activar, o desinstalar. La red no se puede desactivar.
4. Leer y escribir `/var/lib/flavour/state.toml`. Al abrir, reconocer paquetes del catálogo instalados por fuera.
5. Textos en inglés. El usuario lo ejecuta; no hay servicio que lo arranque.
6. Medir el TUI con la misma fórmula. Solo cuenta mientras está abierto.

**Criterio de salida:** instalar y desinstalar un módulo de servicio y una app desde el TUI, sin intervención manual, y ver como instalada una app metida con apt por fuera.

## Fase 4: catálogo de medición

1. Lista cerrada de apps por las cinco categorías de la v1.
2. En la VM de referencia, ya instalada: instalar el paquete, abrirlo, esperar al estado inicial, anotar `MemTotal - MemAvailable` frente a la línea base, purgar y dejar el sistema como antes de esa medición.
3. Las apps gráficas se miden en el perfil de gestor mínimo, que ya tiene display. Documentar el comando con el que se abre cada una.
4. JSON con paquete, versión, RAM medida, comando de arranque, fecha, point release de Debian y configuración de la VM.
5. Regenerar el catálogo en cada release del proyecto y al cambiar de point release.

**Criterio de salida:** catálogo de navegadores (Falkon y Chromium como mínimo) y, a continuación, el resto de categorías de la v1. Dos corridas del mismo paquete dan cifras cercanas. El TUI ordena con esos números.

## Fase 5: instalador y perfiles

1. Debian Installer con preseed del flavour y particionado interactivo: BIOS y UEFI, disco completo o manual, dual boot y LUKS opcional.
2. Los cuatro perfiles. Cada uno define paquetes y servicios. Ninguno activa audio, ssh, timesync ni dbus salvo que el usuario lo pida en las preguntas del instalador.
3. Medir entorno ligero y entorno completo en la VM instalada. El completo es el más bajo entre LXDE, LXQt y Xfce. Fijar sus objetivos de RAM con esa mediana.
4. GNOME y KDE Plasma no se empaquetan ni se ofrecen.

**Criterio de salida:** instalar los cuatro perfiles, incluido un dual boot de prueba, y comprobar que cada uno arranca. El gestor mínimo sigue bajo su objetivo o el objetivo ya está ajustado en la fase 1.

## Fase 6: release open source

1. Elegir nombre y licencia, y sustituir la ruta provisional del estado. Añadir cabeceras de copyright.
2. Documentación en inglés: instalación, dual boot, uso del TUI, cómo se escribe un módulo y cómo se mide la RAM.
3. Probar en al menos dos equipos x86_64 reales, con wifi. Si el kernel reducido no arranca alguno, vuelve el kernel de Debian y se remiden las cifras.
4. Dejar escrito que la ISO incluye `non-free-firmware` y que el resto del proyecto es software libre.
5. Repositorio público con CI que regenere la ISO y el catálogo al publicar una release.

## Riesgos

- **30 MB en headless** incluye la memoria del kernel. Con systemd puede no alcanzarse. Si pasa, el objetivo se ajusta con la mediana real; no se cambia la fórmula.
- **Kernel reducido:** menos RAM en la VM puede costar wifi o almacenamiento en los equipos reales. No se publica si no arranca esas máquinas.
- **Cifras de apps** dependen del comando de arranque y de cuándo se da por abierto el estado inicial. Van en el JSON junto a cada cifra.
- **Dual boot y LUKS** añaden casos al instalador. Se usa Debian Installer para no reimplementar el particionado.
- **Catálogo:** se queda viejo si no se regenera en cada point release de Debian 13.
- **Firmware no libre:** hace falta para el wifi real y hay que decirlo en la presentación del proyecto.
- **Paquetes instalados por fuera:** el TUI los reconoce, pero purgar un módulo no debe borrar paquetes ajenos que no estén en ese módulo.
