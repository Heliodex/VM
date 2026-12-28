module proto9fast

go 1.28rc1

// Only the tests use Prototype 8, to run its cases on this machine.
require proto8fast v0.0.0

replace proto8fast => ../../8/fast
