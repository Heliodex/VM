//go:build !p11count

package fast

// Measuring. Built with -tags p11count, the machine adds up the steps of every run, for measure_test.go. Without it the total stays 0.
const counting = false
