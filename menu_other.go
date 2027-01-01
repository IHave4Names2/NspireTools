//go:build !linux

package main

func inMenu(string) bool         { return false }
func setMenu(string, bool) error { return nil }
