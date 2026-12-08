//go:build js || wasm

package enginehost

func (host *Host) maybeStartDesktopQUICUpgrade(_ chan struct{}, _ []byte) {}
