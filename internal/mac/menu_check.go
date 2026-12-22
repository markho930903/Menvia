//go:build darwin

package mac

// An absent result is inconclusive. Keep the original URL inside the native
// driver and recovery journal, never in a dashboard or diagnostics payload.
type MenuCheck struct {
	Visible  bool
	StaleURL string
}

func CheckMenu(ids []string) (map[string]MenuCheck, error) {
	var checks map[string]MenuCheck
	err := perform("checkMenu", ids, &checks)
	return checks, err
}

// LinkMenu attaches or detaches a temporary menuItemLocations entry (self
// bundle, nested helper bundle, or ad-hoc binary URL) when missing from the
// record. Detach compares the original token and preserves external edits.
func LinkMenu(id, original string, attach bool) error {
	return perform("linkMenu", map[string]any{"id": id, "original": original, "attach": attach}, nil)
}

// ButtonsRestored only reads the menu bar when Accessibility is already granted.
func ButtonsRestored(ids []string) bool {
	var visible bool
	return perform("buttonsRestored", ids, &visible) == nil && visible
}
