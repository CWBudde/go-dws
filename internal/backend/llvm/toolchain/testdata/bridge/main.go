// Package main is the c-archive used by the native link smoke test.
package main

import "C"

import "fmt"

// DWSProbe prints its argument and returns the signed negation.
//
//export DWSProbe
func DWSProbe(n C.longlong) C.longlong {
	fmt.Println(int64(n))
	return -n
}

func main() {}
