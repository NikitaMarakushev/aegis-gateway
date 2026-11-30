package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/api/users", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"users": ["alice", "bob"]}`)
	})
	http.HandleFunc("/api/orders", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"orders": [1, 2, 3]}`)
	})
	fmt.Println("Mock backend running on :8081")
	http.ListenAndServe(":8081", nil)
}