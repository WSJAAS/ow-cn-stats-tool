// SPDX-License-Identifier: GPL-3.0-only

// Package patchnotes contains public Overwatch release notes only. It has no
// dependency on player profiles, sign-in or the report transport.
package patchnotes

type Note struct {
	Date     string
	Title    string
	Sections []Section
}

type Section struct {
	Title string
	Mode  string
	Lines []Line
}

type Line struct {
	Kind string
	Text string
}
