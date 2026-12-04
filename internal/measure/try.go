package measure

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// GraphicalSession reports whether a display is available for launching apps.
func GraphicalSession() bool {
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

// Try launches command, waits, and returns the PSS of its process tree in KiB.
// The process group is stopped afterwards. The caller must already be in a
// graphical session; this function does not check that.
func Try(command string, wait time.Duration) (int, error) {
	if strings.TrimSpace(command) == "" {
		return 0, fmt.Errorf("app has no launch command")
	}
	cmd := exec.Command("sh", "-c", command)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pgid := cmd.Process.Pid
	defer func() {
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
		time.Sleep(200 * time.Millisecond)
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		_ = cmd.Wait()
	}()
	time.Sleep(wait)
	kib := pssOfGroup(pgid)
	if kib <= 0 {
		return 0, fmt.Errorf("app exited before it could be measured")
	}
	return kib, nil
}

func pssOfGroup(pgid int) int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	total := 0
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		if processGroup(pid) != pgid {
			continue
		}
		total += processPSS(pid)
	}
	return total
}

func processGroup(pid int) int {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return -1
	}
	text := string(data)
	end := strings.LastIndex(text, ")")
	if end < 0 || end+2 >= len(text) {
		return -1
	}
	fields := strings.Fields(text[end+2:])
	if len(fields) < 3 {
		return -1
	}
	group, err := strconv.Atoi(fields[2])
	if err != nil {
		return -1
	}
	return group
}

func processPSS(pid int) int {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/smaps_rollup", pid))
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "Pss:") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				return 0
			}
			kib, err := strconv.Atoi(fields[1])
			if err != nil {
				return 0
			}
			return kib
		}
	}
	return 0
}
