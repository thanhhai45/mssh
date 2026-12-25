//go:build !linux || !webkit2_41

package jscsignal

func Install() error {
	return nil
}
