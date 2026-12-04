package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"flavour/internal/modules"
	"flavour/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	if len(os.Args) < 2 || os.Args[1] == "tui" {
		if err := runTUI(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	command := os.Args[1]
	fs := flag.NewFlagSet(command, flag.ExitOnError)
	moduleDir := fs.String("modules", envOr("FLAVOUR_MODULES", defaultModules()), "directory of module TOML files")
	statePath := fs.String("state", envOr("FLAVOUR_STATE", "/var/lib/flavour/state.toml"), "enabled-module state file")
	if err := fs.Parse(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	catalog, err := modules.LoadDir(*moduleDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	state, err := modules.LoadState(*statePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	switch command {
	case "apply", "purge":
		if fs.NArg() != 1 {
			usage()
			os.Exit(2)
		}
		id := fs.Arg(0)
		host := modules.ExecHost{}
		if command == "apply" {
			err = modules.Apply(host, catalog, &state, id)
		} else {
			err = modules.Purge(host, catalog, &state, id)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := modules.SaveState(*statePath, state); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "status":
		for _, module := range state.Modules {
			fmt.Printf("%s\torigin=%s\n", module.ID, module.Origin)
		}
		for id, module := range catalog {
			if state.Has(id) {
				continue
			}
			if packagesInstalled(module.Packages) {
				fmt.Printf("%s\torigin=external\n", id)
			}
		}
	default:
		usage()
		os.Exit(2)
	}
}

func packagesInstalled(packages []string) bool {
	if len(packages) == 0 {
		return false
	}
	for _, pkg := range packages {
		cmd := exec.Command("dpkg-query", "-W", "-f", "${Status}", pkg)
		out, err := cmd.Output()
		if err != nil || string(out) != "install ok installed" {
			return false
		}
	}
	return true
}

func defaultModules() string {
	candidates := []string{"/usr/share/flavour/modules", "modules"}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err == nil && info.IsDir() {
			return candidate
		}
	}
	return "modules"
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func runTUI(args []string) error {
	if len(args) > 0 && args[0] == "tui" {
		args = args[1:]
	}
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	moduleDir := fs.String("modules", envOr("FLAVOUR_MODULES", defaultModules()), "directory of module TOML files")
	statePath := fs.String("state", envOr("FLAVOUR_STATE", "/var/lib/flavour/state.toml"), "enabled-module state file")
	keys := fs.String("keys", "", "scripted commands, one per line")
	if err := fs.Parse(args); err != nil {
		return err
	}
	catalog, err := modules.LoadDir(*moduleDir)
	if err != nil {
		return err
	}
	if err := applyMeasuredCatalog(catalog); err != nil {
		return err
	}
	state, err := modules.LoadState(*statePath)
	if err != nil {
		return err
	}
	model := tui.New(catalog, &state, *statePath, modules.ExecHost{}, packageInstalled)
	model.CatalogPath = catalogFilePath()
	if *keys != "" {
		updated, err := tui.RunScript(model, strings.ReplaceAll(*keys, ",", "\n"))
		if err != nil {
			return err
		}
		fmt.Print(updated.View())
		return nil
	}
	_, err = tea.NewProgram(model).Run()
	return err
}

func catalogFilePath() string {
	if path := os.Getenv("FLAVOUR_CATALOG"); path != "" {
		return path
	}
	for _, candidate := range []string{
		"catalog/catalog.json",
		"results/catalog.json",
		"/var/lib/flavour/catalog.json",
		"/usr/share/flavour/catalog.json",
	} {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return ""
}

func applyMeasuredCatalog(catalog map[string]modules.Module) error {
	path := catalogFilePath()
	if path == "" {
		return nil
	}
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	return modules.ApplyCatalogFile(catalog, path)
}

func packageInstalled(pkg string) bool {
	return packagesInstalled([]string{pkg})
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: flavour [tui] [--modules dir] [--state path] [--keys commands]")
	fmt.Fprintln(os.Stderr, "       flavour apply|purge|status [--modules dir] [--state path] [id]")
}
