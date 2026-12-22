package updater

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// The NSIS installer writes to the default 32-bit registry view.
func refreshInstallerVersion(target, version string) error {
	install, err := registry.OpenKey(registry.LOCAL_MACHINE, `Software\Ether`, registry.QUERY_VALUE|registry.WOW64_32KEY)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer install.Close()
	dir, _, err := install.GetStringValue("InstallDir")
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Join(dir, "ether.exe"), filepath.Clean(target)) {
		return nil
	}
	entry, err := registry.OpenKey(registry.LOCAL_MACHINE, `Software\Microsoft\Windows\CurrentVersion\Uninstall\Ether`, registry.SET_VALUE|registry.WOW64_32KEY)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer entry.Close()
	return entry.SetStringValue("DisplayVersion", version)
}
