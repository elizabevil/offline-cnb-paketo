package main

import (
	"fmt"
	"net/http"

	"example.com/private/lib"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, lib.Message())
	})
	_ = http.ListenAndServe(":8080", nil)
}
