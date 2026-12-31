package fast

import "sync/atomic"

// totalSteps is the steps of every run that has ended, when counting.
var totalSteps atomic.Int64
