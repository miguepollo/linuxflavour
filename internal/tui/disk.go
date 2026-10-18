package tui

import (
	"os/exec"
	"strconv"
	"strings"
)

// QueryDisk returns the installed size in KiB of the packages, from dpkg
// when they are installed and from apt-cache otherwise.
func QueryDisk(packages []string) (int, bool) {
	if len(packages) == 0 {
		return 0, false
	}
	sum := 0
	known := false
	for _, pkg := range packages {
		kib, ok := packageDisk(pkg)
		if !ok {
			continue
		}
		sum += kib
		known = true
	}
	return sum, known
}

func packageDisk(pkg string) (int, bool) {
	out, err := exec.Command("dpkg-query", "-W", "-f", "${Installed-Size}", pkg).Output()
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		out, err = exec.Command("apt-cache", "show", pkg).Output()
		if err != nil {
			return 0, false
		}
		for _, line := range strings.Split(string(out), "\n") {
			if strings.HasPrefix(line, "Installed-Size: ") {
				return atoiTrim(strings.TrimPrefix(line, "Installed-Size: "))
			}
		}
		return 0, false
	}
	return atoiTrim(string(out))
}

func atoiTrim(text string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return 0, false
	}
	return n, true
}
