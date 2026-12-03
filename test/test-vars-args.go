package main

import (
	"fmt"
)

func myfun(format string, args ...any) {
	fmt.Printf(format, args...)	
}

func main() {
	myfun("s:%s v:%d", "ben ning", 68)
}