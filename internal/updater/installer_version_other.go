//go:build !windows

package updater

func refreshInstallerVersion(_, _ string) error { return nil }
