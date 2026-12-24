// Package fixture explains itself, which the code should do instead.
package fixture

// Copyright 2026 sits below the package clause, so it is not a license header.
var count int

/*
A block comment is still a comment.
*/
func Add() int {
	count++ // trailing note
	return count
}

//go:noinline
// a note under a directive is still a comment
func Sub() int {
	count--
	return count
}
