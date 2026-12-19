//go:build !darwin || !cgo

package main

import "errors"

// Anonymous music access still works on builds without Security.framework.
type keychainVault string

var errNoStore = errors.New("macOS Keychain unavailable")

func (keychainVault) get(string) (string, error) { return "", errNoStore }
func (keychainVault) put(string, string) error   { return errNoStore }
