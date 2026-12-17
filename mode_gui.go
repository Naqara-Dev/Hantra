//go:build !server

package main

// headless is true for the server build (`-tags server`), which has no
// window and only offers the command line.
const headless = false
