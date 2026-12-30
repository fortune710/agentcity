package metrics

import "math"

// Footprint is a clamped building lot size.
type Footprint struct {
	W int
	D int
}

// FootprintFromFuncs derives footprint from function/method count (1..6).
func FootprintFromFuncs(funcCount int) Footprint {
	if funcCount < 1 {
		funcCount = 1
	}
	side := int(math.Ceil(math.Sqrt(float64(funcCount))))
	if side < 1 {
		side = 1
	}
	if side > 6 {
		side = 6
	}
	return Footprint{W: side, D: side}
}

// EstimateFuncCount is a cheap heuristic for footprint when AST is unavailable.
func EstimateFuncCount(src []byte) int {
	n := bytesCount(src, []byte("func ")) + bytesCount(src, []byte("function ")) + bytesCount(src, []byte("def "))
	if n < 1 {
		n = 1
	}
	return n
}

func bytesCount(b, sep []byte) int {
	if len(sep) == 0 {
		return 0
	}
	count := 0
	for {
		i := indexOf(b, sep)
		if i < 0 {
			return count
		}
		count++
		b = b[i+len(sep):]
	}
}

func indexOf(b, sep []byte) int {
	for i := 0; i+len(sep) <= len(b); i++ {
		ok := true
		for j := range sep {
			if b[i+j] != sep[j] {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}
