//go:build darwin && cgo

package main

import (
	"errors"
	"github.com/keybase/go-keychain"
)

// Each Magpie configuration has its own namespace. Secrets are passed directly
// to Security.framework, never through shell arguments or environment variables.
type keychainVault string

func (v keychainVault) get(source string) (string, error) {
	b, err := keychain.GetGenericPassword(string(v), source, "Music for Magpie · "+source, "")
	return string(b), err
}
func (v keychainVault) put(source, value string) error {
	if value == "" {
		err := keychain.DeleteGenericPasswordItem(string(v), source)
		if errors.Is(err, keychain.ErrorItemNotFound) {
			return nil
		}
		return err
	}
	item := keychain.NewGenericPassword(string(v), source, "Music for Magpie · "+source, []byte(value), "")
	item.SetAccessible(keychain.AccessibleWhenUnlockedThisDeviceOnly)
	item.SetSynchronizable(keychain.SynchronizableNo)
	err := keychain.AddItem(item)
	if !errors.Is(err, keychain.ErrorDuplicateItem) {
		return err
	}
	query := keychain.NewItem()
	query.SetSecClass(keychain.SecClassGenericPassword)
	query.SetService(string(v))
	query.SetAccount(source)
	update := keychain.NewItem()
	update.SetData([]byte(value))
	return keychain.UpdateItem(query, update)
}
