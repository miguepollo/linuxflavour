package modules

import "sort"

// SortedApps orders apps from the lowest measured RAM to the highest.
// Apps without a measurement stay after the measured ones, by name.
func SortedApps(apps []App) []App {
	out := append([]App(nil), apps...)
	sort.Slice(out, func(i, j int) bool {
		iKnown := out[i].RAMKiB > 0
		jKnown := out[j].RAMKiB > 0
		if iKnown != jKnown {
			return iKnown
		}
		if out[i].RAMKiB != out[j].RAMKiB {
			return out[i].RAMKiB < out[j].RAMKiB
		}
		return out[i].Name < out[j].Name
	})
	return out
}
