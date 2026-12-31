module proto11

go 1.28rc1

// Prototype 10 is only for the test that compares the two (fast/same_test.go).
require proto10 v0.0.0

replace proto10 => ../10
