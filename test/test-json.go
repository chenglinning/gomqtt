package main

import (
	"fmt"
	"log"

//	"encoding/json/jsontext"
	"encoding/json/v2"
)

func main() {
	type Pet struct {
		Name    string    `json:"name"`
		Species string    `json:"species"`
		Breed   string    `json:"bread"`
		Timestamps int64  `json:"timestamps"`
	}

	p := Pet{
		Name:    "Oliver",
		Species: "Dog",
		Breed:   "Goldendoodle",
		Timestamps: 30000,
	}

//	b, err := json.Marshal(p, jsontext.Multiline(true))
	b, err := json.Marshal(p)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(string(b))
}
