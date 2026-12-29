//go:build lite

package main

// The standalone panel does not start the LAN server or a child process.
func main() { runPanel() }
